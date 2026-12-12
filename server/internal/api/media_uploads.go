package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/Teamthy/i-confess/internal/auth"
	"github.com/Teamthy/i-confess/internal/httpx"
	"github.com/Teamthy/i-confess/internal/jobs"
	"github.com/Teamthy/i-confess/internal/mediaupload"
	"github.com/Teamthy/i-confess/internal/storage"
	"github.com/Teamthy/i-confess/internal/store"
	"github.com/Teamthy/i-confess/internal/voicedata"
	"github.com/Teamthy/i-confess/internal/voicegov"
	"github.com/google/uuid"
)

// Direct media uploads (docs/MEDIA-UPLOADS.md).
//
//	POST   /admin/media/uploads                 start: validate, open a multipart upload
//	POST   /admin/media/uploads/{id}/parts      sign part URLs (the browser PUTs to them)
//	GET    /admin/media/uploads/{id}            state, steps, and the parts storage holds (resume)
//	POST   /admin/media/uploads/{id}/complete   join the parts and queue processing
//	POST   /admin/media/uploads/{id}/retry      re-queue a failed upload
//	DELETE /admin/media/uploads/{id}            cancel and abort the multipart upload
//	GET    /admin/media/uploads/{id}/playback   short-lived signed URL for a copy
//	GET    /admin/media/uploads                 the queue
//	GET    /admin/media/config                  formats, limits and mode for the client
//
// The API never holds the bytes. Processing runs on the job queue: verify
// (stream, SHA-256, size, magic bytes), probe (ffprobe), transcode (ffmpeg:
// loudness-normalised AAC for audio and video, resized JPEGs for images), then
// publish (a voice recording is registered and handed to the voice feeder).

// JobMediaProcess processes one completed upload.
const JobMediaProcess = "media.process"

const (
	mediaUploadTTL   = 24 * time.Hour
	mediaPartURLTTL  = time.Hour
	mediaPlaybackTTL = 15 * time.Minute
	mediaMaxAttempts = 4
	// lvlMedia admits the roles that upload media. Voice source media is
	// further limited to the voice team inside the handler.
	lvlMedia = "audio_producer,voice_manager,content_admin"
)

// SetMediaUploads enables direct uploads over the raw object store (not the
// scoped signer: multipart and streaming reads are provider features).
func (h *Handler) SetMediaUploads(objects storage.ObjectStorage, tools mediaupload.Tools, jobTimeout time.Duration) {
	h.media = store.NewMediaUploadStore(h.db)
	h.mediaObjects = objects
	h.mediaTools = tools
	h.mediaJobTimeout = jobTimeout
	if h.queue != nil {
		h.queue.Register(JobMediaProcess, h.runMediaProcess)
	}
}

// MediaTools reports the media binaries this server found.
func (h *Handler) MediaTools() mediaupload.Tools { return h.mediaTools }

func (h *Handler) mediaMultipart() (storage.MultipartStore, bool) {
	if h.media == nil || h.mediaObjects == nil {
		return nil, false
	}
	return storage.AsMultipart(h.mediaObjects)
}

func (h *Handler) requireMedia(w http.ResponseWriter) (storage.MultipartStore, bool) {
	mp, ok := h.mediaMultipart()
	if !ok || h.queue == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "direct uploads are not available: object storage is not configured for them on this server")
		return nil, false
	}
	return mp, true
}

func canFileVoiceRights(r *http.Request) bool {
	c := auth.FromContext(r)
	return c != nil && (c.Role == auth.RoleSuperAdmin || c.Role == auth.RoleVoiceManager)
}

// isVoicePurpose is true for uploads that belong to a minister voice and are
// visible to the voice team only.
func isVoicePurpose(p string) bool {
	return p == string(mediaupload.PurposeVoiceRecording) || p == string(mediaupload.PurposeRightsDocument)
}

func canUploadVoiceMedia(r *http.Request) bool {
	c := auth.FromContext(r)
	if c == nil {
		return false
	}
	switch c.Role {
	case auth.RoleSuperAdmin, auth.RoleVoiceManager, auth.RoleAudioProducer:
		return true
	}
	return false
}

// ---------------------------------------------------------------- config

func (h *Handler) adminMediaConfig(w http.ResponseWriter, r *http.Request) {
	mode := "unavailable"
	if mp, ok := h.mediaMultipart(); ok {
		mode = mp.DirectMode()
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"mode":           mode,
		"rules":          mediaupload.Rules(),
		"transcoder":     h.mediaTools.FFmpeg != "",
		"prober":         h.mediaTools.FFprobe != "",
		"maxParallel":    4,
		"partUrlTtlSecs": int(mediaPartURLTTL.Seconds()),
		"uploadTtlHours": int(mediaUploadTTL.Hours()),
		"steps":          append([]string{"upload"}, mediaupload.StepNames...),
	})
}

// ---------------------------------------------------------------- start

type startUploadReq struct {
	Purpose     string            `json:"purpose"`
	Filename    string            `json:"filename"`
	Size        int64             `json:"size"`
	ContentType string            `json:"contentType"`
	SHA256      string            `json:"sha256"`
	VoiceID     string            `json:"voiceId"`
	Metadata    map[string]string `json:"metadata"`
}

var mediaSHA256 = regexp.MustCompile(`^[0-9a-f]{64}$`)

// mediaMetaKeys are the metadata fields kept per purpose. Anything else the
// client sends is dropped.
var mediaMetaKeys = map[mediaupload.Purpose][]string{
	mediaupload.PurposeVoiceRecording: {"title", "rightsDocumentId", "sourceType", "recordingDate", "sourceUrl", "speaker",
		"language", "processingPermission", "trainingAllowed", "sourceAttestation"},
	mediaupload.PurposeRightsDocument: {"title", "documentType"},
	mediaupload.PurposeAudio:          {"title", "description", "language"},
	mediaupload.PurposeImage:          {"title", "alt", "description"},
}

func (h *Handler) adminStartUpload(w http.ResponseWriter, r *http.Request) {
	mp, ok := h.requireMedia(w)
	if !ok {
		return
	}
	var req startUploadReq
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	purpose := mediaupload.Purpose(req.Purpose)
	format, err := mediaupload.Check(purpose, req.Filename, req.Size)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	sha := strings.ToLower(strings.TrimSpace(req.SHA256))
	if sha != "" && !mediaSHA256.MatchString(sha) {
		httpx.WriteError(w, http.StatusBadRequest, "sha256 must be 64 lowercase hex characters")
		return
	}
	meta := map[string]string{}
	for _, k := range mediaMetaKeys[purpose] {
		if v := strings.TrimSpace(req.Metadata[k]); v != "" {
			if len(v) > 2000 {
				v = v[:2000]
			}
			meta[k] = v
		}
	}
	id := "upl_" + uuid.NewString()
	var key string
	switch purpose {
	case mediaupload.PurposeVoiceRecording:
		if !canUploadVoiceMedia(r) {
			httpx.WriteError(w, http.StatusForbidden, "voice source media can be uploaded by the voice team only (voice manager or audio producer)")
			return
		}
		if msg := h.checkVoiceUploadMeta(r.Context(), req.VoiceID, meta); msg != "" {
			httpx.WriteError(w, http.StatusBadRequest, msg)
			return
		}
		if _, ok := h.authorizeVoice(w, r, req.VoiceID, voicegov.Request{Action: voicegov.ActionIngestRecording}); !ok {
			return
		}
		key = fmt.Sprintf("voice-private/voices/%s/uploads/%s/original%s", req.VoiceID, id, format.Ext)
	case mediaupload.PurposeRightsDocument:
		if !canFileVoiceRights(r) {
			httpx.WriteError(w, http.StatusForbidden, "rights documents are filed by a voice manager")
			return
		}
		if meta["title"] == "" {
			httpx.WriteError(w, http.StatusBadRequest, "title is required")
			return
		}
		switch meta["documentType"] {
		case "":
			meta["documentType"] = "voice_license"
		case "voice_license", "recording_release", "amendment", "termination":
		default:
			httpx.WriteError(w, http.StatusBadRequest, "documentType must be voice_license, recording_release, amendment or termination")
			return
		}
		if h.vplat == nil {
			httpx.WriteError(w, http.StatusServiceUnavailable, "the voice platform is not configured")
			return
		}
		if g, err := h.vplat.Grant(r.Context(), req.VoiceID); err != nil || g == nil {
			httpx.WriteError(w, http.StatusNotFound, "voice not found")
			return
		}
		key = fmt.Sprintf("voice-private/voices/%s/rights/%s/original%s", req.VoiceID, id, format.Ext)
	case mediaupload.PurposeAudio:
		req.VoiceID = ""
		key = fmt.Sprintf("media/audio/%s/original%s", id, format.Ext)
	case mediaupload.PurposeImage:
		req.VoiceID = ""
		key = fmt.Sprintf("media/images/%s/original%s", id, format.Ext)
	}
	if !storage.ValidKey(key) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid voice id")
		return
	}
	actorID, actor := actorOf(r)
	uploadID, err := mp.CreateMultipartUpload(r.Context(), key, format.MIME, map[string]string{"upload_id": id, "purpose": string(purpose)})
	if err != nil {
		log.Printf("media: start %s: %v", id, err)
		httpx.WriteError(w, http.StatusServiceUnavailable, "object storage refused the upload; try again")
		return
	}
	partSize, parts := mediaupload.PartPlan(req.Size, mp.DirectMode() == "direct")
	up := &store.MediaUpload{ID: id, Purpose: string(purpose), Kind: string(format.Kind), Filename: safeFilename(req.Filename),
		Ext: format.Ext, ContentType: format.MIME, SizeBytes: req.Size, PartSize: partSize, PartCount: parts, StorageKey: key,
		ProviderUploadID: uploadID, UploadMode: mp.DirectMode(), DeclaredSHA256: sha, VoiceID: req.VoiceID, Metadata: meta,
		CreatedBy: actorID, CreatedByEmail: actor}
	if err := h.media.Create(r.Context(), up, mediaUploadTTL); err != nil {
		_ = mp.AbortMultipartUpload(context.WithoutCancel(r.Context()), key, uploadID)
		httpx.WriteError(w, http.StatusInternalServerError, "failed to record the upload")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"upload": up})
}

// checkVoiceUploadMeta validates rights metadata before any bytes move.
func (h *Handler) checkVoiceUploadMeta(ctx context.Context, voiceID string, meta map[string]string) string {
	if strings.TrimSpace(voiceID) == "" {
		return "voiceId is required for voice source media"
	}
	if meta["title"] == "" || meta["rightsDocumentId"] == "" {
		return "title and rightsDocumentId are required"
	}
	if !voicedata.ValidSource(voicedata.SourceType(meta["sourceType"])) {
		return "sourceType must be upload, authorized_archive or studio_session"
	}
	if meta["sourceAttestation"] != "true" {
		return "sourceAttestation is required: confirm the file was supplied by or for the rights holder under the rights document, not downloaded from a platform by anyone else"
	}
	if h.vplat != nil {
		ok, err := h.vplat.RightsDocumentOnFile(ctx, voiceID, meta["rightsDocumentId"])
		if err == nil && !ok {
			return fmt.Sprintf("rights document %q is not on file for this voice", meta["rightsDocumentId"])
		}
	}
	return ""
}

func safeFilename(name string) string {
	name = strings.TrimSpace(name)
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	if len(name) > 200 {
		name = name[len(name)-200:]
	}
	return name
}

// ---------------------------------------------------------------- parts

func (h *Handler) loadUpload(w http.ResponseWriter, r *http.Request) (*store.MediaUpload, bool) {
	up, err := h.media.Get(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrMediaNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "upload not found")
		return nil, false
	}
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to load the upload")
		return nil, false
	}
	if isVoicePurpose(up.Purpose) && !canUploadVoiceMedia(r) {
		httpx.WriteError(w, http.StatusForbidden, "voice uploads are visible to the voice team only")
		return nil, false
	}
	return up, true
}

func (h *Handler) adminSignParts(w http.ResponseWriter, r *http.Request) {
	mp, ok := h.requireMedia(w)
	if !ok {
		return
	}
	up, ok := h.loadUpload(w, r)
	if !ok {
		return
	}
	if up.Status != store.MediaPending && up.Status != store.MediaUploading {
		httpx.WriteError(w, http.StatusConflict, "this upload is "+up.Status+"; parts can no longer be sent")
		return
	}
	var req struct {
		Parts []int `json:"parts"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || len(req.Parts) == 0 || len(req.Parts) > 100 {
		httpx.WriteError(w, http.StatusBadRequest, "parts must list 1 to 100 part numbers")
		return
	}
	urls := make(map[int]string, len(req.Parts))
	for _, n := range req.Parts {
		if n < 1 || n > up.PartCount {
			httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("part %d is outside 1..%d", n, up.PartCount))
			return
		}
		u, err := mp.PresignUploadPart(r.Context(), up.StorageKey, up.ProviderUploadID, n, mediaPartURLTTL)
		if err != nil {
			httpx.WriteError(w, http.StatusServiceUnavailable, "could not sign the part URL")
			return
		}
		urls[n] = u
	}
	_ = h.media.MarkUploading(r.Context(), up.ID)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"urls": urls, "expiresInSecs": int(mediaPartURLTTL.Seconds())})
}

func (h *Handler) adminGetUpload(w http.ResponseWriter, r *http.Request) {
	up, ok := h.loadUpload(w, r)
	if !ok {
		return
	}
	out := map[string]any{"upload": h.mediaView(up)}
	// For resume: the parts storage already holds.
	if mp, ok := h.mediaMultipart(); ok && (up.Status == store.MediaPending || up.Status == store.MediaUploading) {
		if parts, err := mp.ListParts(r.Context(), up.StorageKey, up.ProviderUploadID); err == nil {
			out["uploadedParts"] = parts
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// mediaView adds the derivative roles (keys stay server-side).
func (h *Handler) mediaView(up *store.MediaUpload) map[string]any {
	roles := make([]string, 0, len(up.Derivatives))
	for _, d := range up.Derivatives {
		roles = append(roles, d.Role)
	}
	return map[string]any{"id": up.ID, "purpose": up.Purpose, "kind": up.Kind, "status": up.Status, "stage": up.Stage,
		"filename": up.Filename, "ext": up.Ext, "contentType": up.ContentType, "sizeBytes": up.SizeBytes,
		"partSize": up.PartSize, "partCount": up.PartCount, "uploadMode": up.UploadMode, "sha256": up.SHA256,
		"voiceId": up.VoiceID, "metadata": up.Metadata, "probe": up.Probe, "steps": up.Steps, "resultRef": up.ResultRef,
		"attempts": up.Attempts, "error": up.Error, "createdBy": up.CreatedByEmail, "createdAt": up.CreatedAt,
		"updatedAt": up.UpdatedAt, "completedAt": up.CompletedAt, "expiresAt": up.ExpiresAt, "copies": roles}
}

// ---------------------------------------------------------------- complete

func (h *Handler) adminCompleteUpload(w http.ResponseWriter, r *http.Request) {
	mp, ok := h.requireMedia(w)
	if !ok {
		return
	}
	up, ok := h.loadUpload(w, r)
	if !ok {
		return
	}
	if up.Status != store.MediaPending && up.Status != store.MediaUploading {
		httpx.WriteError(w, http.StatusConflict, "this upload is already "+up.Status)
		return
	}
	var req struct {
		Parts []storage.CompletedPart `json:"parts"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if len(req.Parts) != up.PartCount {
		httpx.WriteError(w, http.StatusBadRequest, fmt.Sprintf("expected %d parts, got %d", up.PartCount, len(req.Parts)))
		return
	}
	if err := mp.CompleteMultipartUpload(r.Context(), up.StorageKey, up.ProviderUploadID, req.Parts); err != nil {
		log.Printf("media: complete %s: %v", up.ID, err)
		httpx.WriteError(w, http.StatusBadRequest, "storage could not join the parts: re-send the missing parts and try again")
		return
	}
	steps := setStep(up.Steps, "upload", mediaupload.StepDone, fmt.Sprintf("%d part(s), %s, %s", up.PartCount,
		mediaupload.HumanBytes(up.SizeBytes), map[string]string{"direct": "sent straight to object storage", "api": "sent through the API (local storage)"}[up.UploadMode]))
	if err := h.media.MarkCompleted(r.Context(), up.ID, steps); err != nil {
		httpx.WriteError(w, http.StatusConflict, "this upload changed state; reload it")
		return
	}
	h.enqueueMediaProcess(r.Context(), up.ID, 0)
	up, _ = h.media.Get(r.Context(), up.ID)
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"upload": h.mediaView(up)})
}

func (h *Handler) enqueueMediaProcess(ctx context.Context, id string, cycle int) {
	jobID, err := h.queue.Enqueue(ctx, jobs.Job{Type: JobMediaProcess, MaxAttempts: mediaMaxAttempts,
		IdempotencyKey: fmt.Sprintf("media:%s:%d", id, cycle), Payload: map[string]any{"upload_id": id}})
	if err == nil || errors.Is(err, jobs.ErrDuplicateJob) {
		_ = h.media.SetJob(ctx, id, jobID)
		return
	}
	log.Printf("media: enqueue %s: %v", id, err)
	if up, gerr := h.media.Get(ctx, id); gerr == nil {
		_ = h.media.Fail(ctx, id, up.Steps, "could not queue processing: "+err.Error(), true)
	}
}

func (h *Handler) adminRetryUpload(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireMedia(w); !ok {
		return
	}
	up, ok := h.loadUpload(w, r)
	if !ok {
		return
	}
	if up.Status != store.MediaFailed {
		httpx.WriteError(w, http.StatusConflict, "only a failed upload can be retried")
		return
	}
	steps := up.Steps
	for _, n := range mediaupload.StepNames {
		steps = setStep(steps, n, mediaupload.StepPending, "")
	}
	if err := h.media.MarkRetry(r.Context(), up.ID, steps); err != nil {
		httpx.WriteError(w, http.StatusConflict, "this upload changed state; reload it")
		return
	}
	h.enqueueMediaProcess(r.Context(), up.ID, int(time.Now().Unix()))
	up, _ = h.media.Get(r.Context(), up.ID)
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"upload": h.mediaView(up)})
}

func (h *Handler) adminCancelUpload(w http.ResponseWriter, r *http.Request) {
	mp, ok := h.requireMedia(w)
	if !ok {
		return
	}
	up, ok := h.loadUpload(w, r)
	if !ok {
		return
	}
	if err := h.media.Cancel(r.Context(), up.ID); err != nil {
		httpx.WriteError(w, http.StatusConflict, "this upload is "+up.Status+" and cannot be cancelled")
		return
	}
	if up.Status != store.MediaFailed {
		_ = mp.AbortMultipartUpload(context.WithoutCancel(r.Context()), up.StorageKey, up.ProviderUploadID)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"cancelled": up.ID})
}

func (h *Handler) adminListUploads(w http.ResponseWriter, r *http.Request) {
	if h.media == nil {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"uploads": []any{}, "counts": map[string]int{}})
		return
	}
	q := r.URL.Query()
	f := store.MediaFilter{Purpose: q.Get("purpose"), Status: q.Get("status"), VoiceID: q.Get("voiceId")}
	if !canUploadVoiceMedia(r) {
		if isVoicePurpose(f.Purpose) {
			httpx.WriteJSON(w, http.StatusOK, map[string]any{"uploads": []any{}})
			return
		}
	}
	list, err := h.media.List(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to list uploads")
		return
	}
	out := make([]map[string]any, 0, len(list))
	for _, up := range list {
		if isVoicePurpose(up.Purpose) && !canUploadVoiceMedia(r) {
			continue
		}
		out = append(out, h.mediaView(up))
	}
	counts, _ := h.media.Counts(r.Context())
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"uploads": out, "counts": counts})
}

func (h *Handler) adminUploadPlayback(w http.ResponseWriter, r *http.Request) {
	up, ok := h.loadUpload(w, r)
	if !ok {
		return
	}
	if up.Status != store.MediaReady {
		httpx.WriteError(w, http.StatusConflict, "the upload is not ready")
		return
	}
	role := r.URL.Query().Get("copy")
	key := ""
	if role == "" || role == "original" {
		key = up.StorageKey
	}
	for _, d := range up.Derivatives {
		if d.Role == role {
			key = d.Key
		}
	}
	if key == "" {
		httpx.WriteError(w, http.StatusNotFound, "no such copy")
		return
	}
	u, err := h.signer.GenerateSignedURL(r.Context(), key, mediaPlaybackTTL)
	if err != nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "could not sign the playback URL")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"url": u, "expiresInSecs": int(mediaPlaybackTTL.Seconds())})
}

// ---------------------------------------------------------------- job

func setStep(steps []mediaupload.Step, name, status, detail string) []mediaupload.Step {
	out := append([]mediaupload.Step(nil), steps...)
	at := time.Now().UTC().Format(time.RFC3339)
	for i := range out {
		if out[i].Name == name {
			out[i].Status, out[i].Detail, out[i].At = status, detail, at
			return out
		}
	}
	return append(out, mediaupload.Step{Name: name, Status: status, Detail: detail, At: at})
}

type mediaObjectIO struct {
	open   storage.Opener
	signer storage.ObjectStorage
}

func (m mediaObjectIO) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	return m.open.Open(ctx, key)
}
func (m mediaObjectIO) Upload(ctx context.Context, key string, data []byte, meta map[string]string) error {
	return m.signer.Upload(ctx, key, data, meta)
}

func (h *Handler) runMediaProcess(ctx context.Context, job *jobs.Job) error {
	id, _ := job.Payload["upload_id"].(string)
	up, err := h.media.Get(ctx, id)
	if err != nil {
		return jobs.Permanent(err)
	}
	if up.Status != store.MediaProcessing {
		return nil
	}
	opener, ok := storage.AsOpener(h.mediaObjects)
	if !ok {
		return jobs.Permanent(errors.New("object storage cannot stream objects"))
	}
	format, ok := mediaupload.FormatFor(up.Ext)
	if !ok {
		return jobs.Permanent(fmt.Errorf("unknown extension %q", up.Ext))
	}
	if h.mediaJobTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, h.mediaJobTimeout)
		defer cancel()
	}
	steps := up.Steps
	stage := up.Stage
	persist := func() { _ = h.media.Progress(context.WithoutCancel(ctx), up.ID, stage, steps, job.Attempts) }
	proc := &mediaupload.Processor{Store: mediaObjectIO{open: opener, signer: h.signer}, Tools: h.mediaTools, TempDir: os.TempDir(),
		OnStep: func(s mediaupload.Step) {
			steps, stage = setStep(steps, s.Name, s.Status, s.Detail), s.Name
			persist()
		}}
	derived := up.StorageKey[:strings.LastIndex(up.StorageKey, "/")]
	res, err := proc.Run(ctx, mediaupload.Input{Purpose: mediaupload.Purpose(up.Purpose), Format: format, Key: up.StorageKey,
		DeclaredSize: up.SizeBytes, DeclaredSHA256: up.DeclaredSHA256, DerivedPrefix: derived})
	if err == nil {
		steps = setStep(steps, mediaupload.StepPublish, mediaupload.StepRunning, "")
		stage = mediaupload.StepPublish
		persist()
		var ref, detail string
		ref, detail, err = h.publishUpload(ctx, up, res)
		if err == nil {
			steps = setStep(steps, mediaupload.StepPublish, mediaupload.StepDone, detail)
			if ferr := h.media.Finish(context.WithoutCancel(ctx), up.ID, res, steps, ref); ferr != nil {
				return ferr
			}
			return nil
		}
		steps = setStep(steps, mediaupload.StepPublish, mediaupload.StepFailed, err.Error())
	}
	final := mediaupload.IsValidation(err) || job.Attempts >= job.MaxAttempts
	msg := err.Error()
	if !final {
		msg = fmt.Sprintf("attempt %d of %d failed, retrying: %s", job.Attempts, job.MaxAttempts, msg)
	}
	_ = h.media.Fail(context.WithoutCancel(ctx), up.ID, steps, msg, final)
	if mediaupload.IsValidation(err) {
		return jobs.Permanent(err)
	}
	return err
}

// publishUpload hands a processed file to its destination.
func (h *Handler) publishUpload(ctx context.Context, up *store.MediaUpload, res *mediaupload.Result) (ref, detail string, err error) {
	switch mediaupload.Purpose(up.Purpose) {
	case mediaupload.PurposeVoiceRecording:
		return h.publishVoiceRecording(ctx, up, res)
	case mediaupload.PurposeRightsDocument:
		if h.vplat == nil {
			return "", "", errors.New("the voice platform is not configured")
		}
		id, err := h.vplat.AddRightsDocument(ctx, up.VoiceID, up.Metadata["documentType"], up.Metadata["title"], up.StorageKey, res.SHA256, up.CreatedByEmail)
		if err != nil {
			return "", "", err
		}
		return id, "Filed as rights document " + id + " with SHA-256 " + res.SHA256[:12] + "…", nil
	case mediaupload.PurposeImage:
		return "", "Stored in the media library (original kept privately, display and thumbnail copies made)", nil
	default:
		return "", "Stored in the media library", nil
	}
}

// publishVoiceRecording registers the upload as a licensed source recording,
// exactly as the multipart form endpoint does, after re-checking rights: a
// grant can be suspended while a large file is uploading.
func (h *Handler) publishVoiceRecording(ctx context.Context, up *store.MediaUpload, res *mediaupload.Result) (string, string, error) {
	if h.vplat == nil {
		return "", "", errors.New("the voice platform is not configured")
	}
	g, err := h.vplat.Grant(ctx, up.VoiceID)
	if err != nil {
		return "", "", err
	}
	if g == nil {
		return "", "", &mediaupload.ValidationError{Err: errors.New("the voice no longer exists")}
	}
	if d := voicegov.Authorize(g, voicegov.Request{Action: voicegov.ActionIngestRecording}); !d.Allowed {
		return "", "", &mediaupload.ValidationError{Err: fmt.Errorf("rights no longer permit intake: %s", firstNonEmpty(d.Detail, string(d.Reason)))}
	}
	m := up.Metadata
	lang := m["language"]
	if lang == "" {
		lang = "en"
	}
	rec := &store.Recording{VoiceID: up.VoiceID, SourceType: m["sourceType"], SourceURL: m["sourceUrl"], Title: m["title"],
		RecordingDate: m["recordingDate"], Speaker: m["speaker"], RightsDocumentID: m["rightsDocumentId"],
		ProcessingPermission: m["processingPermission"] == "true", TrainingAllowed: m["trainingAllowed"] == "true",
		StorageKey: up.StorageKey, SHA256: res.SHA256, Language: lang, UploadedBy: up.CreatedByEmail}
	if err := h.vplat.CreateRecording(ctx, rec); err != nil {
		return "", "", &mediaupload.ValidationError{Err: err}
	}
	h.registerRecordingIntake(ctx, rec, int(res.Size), up.Ext)
	detail := "Registered as recording " + rec.ID + " and handed to the voice feeder"
	switch {
	case !rec.ProcessingPermission:
		detail += " (held: the licence does not permit processing)"
	case h.vworker == nil:
		detail += " (waiting: no intake worker is configured on this server)"
	default:
		detail += "; digestion queued"
	}
	return rec.ID, detail, nil
}

// registerRecordingIntake starts the feeder run for a newly stored recording
// and queues digestion when the licence and the server allow it. Shared by
// the multipart form endpoint and direct uploads.
func (h *Handler) registerRecordingIntake(ctx context.Context, rec *store.Recording, size int, ext string) {
	h.feederIntakeUploaded(ctx, rec, size, ext)
	if !rec.ProcessingPermission {
		return
	}
	if h.vworker == nil || h.queue == nil {
		h.feederIntakeHeld(ctx, rec.ID, "no intake worker is configured on this server (VOICE_WORKER_URL); re-ingest once one is")
		return
	}
	h.enqueueIngest(ctx, rec)
}

// StartMediaUploadSweeper aborts abandoned uploads so storage does not keep
// paying for parts nobody will complete.
func (h *Handler) StartMediaUploadSweeper(ctx context.Context) {
	if h.media == nil {
		return
	}
	go func() {
		t := time.NewTicker(15 * time.Minute)
		defer t.Stop()
		for {
			h.sweepMediaUploads(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

func (h *Handler) sweepMediaUploads(ctx context.Context) int {
	list, err := h.media.Expired(ctx, time.Now(), 100)
	if err != nil {
		return 0
	}
	mp, _ := h.mediaMultipart()
	n := 0
	for _, up := range list {
		if mp != nil && up.ProviderUploadID != "" {
			if err := mp.AbortMultipartUpload(ctx, up.StorageKey, up.ProviderUploadID); err != nil {
				log.Printf("media: abort expired %s: %v", up.ID, err)
				continue
			}
		}
		if h.media.MarkExpired(ctx, up.ID) == nil {
			n++
		}
	}
	return n
}

// mediaReady answers 503 until SetMediaUploads has run, so the routes can be
// registered (and checked by the role matrix) on every handler.
func (h *Handler) mediaReady(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if h.media == nil || h.mediaObjects == nil {
			httpx.WriteError(w, http.StatusServiceUnavailable, "media uploads are not configured")
			return
		}
		next(w, r)
	}
}

func (h *Handler) registerMediaUploadRoutes(mux *http.ServeMux) {
	for _, pfx := range []string{"", "/v1"} {
		h.route(mux, "GET "+pfx+"/admin/media/config", lvlMedia, "admin-media", "Accepted formats, size limits and upload mode", nil, h.mediaReady(h.adminMediaConfig))
		h.route(mux, "GET "+pfx+"/admin/media/uploads", lvlMedia, "admin-media", "Upload queue with processing steps", nil, h.mediaReady(h.adminListUploads))
		h.route(mux, "POST "+pfx+"/admin/media/uploads", lvlMedia, "admin-media", "Start a direct multipart upload", nil, h.mediaReady(h.adminStartUpload))
		h.route(mux, "GET "+pfx+"/admin/media/uploads/{id}", lvlMedia, "admin-media", "One upload, with the parts storage holds", nil, h.mediaReady(h.adminGetUpload))
		h.route(mux, "POST "+pfx+"/admin/media/uploads/{id}/parts", lvlMedia, "admin-media", "Sign part upload URLs", nil, h.mediaReady(h.adminSignParts))
		h.route(mux, "POST "+pfx+"/admin/media/uploads/{id}/complete", lvlMedia, "admin-media", "Join the parts and queue processing", nil, h.mediaReady(h.adminCompleteUpload))
		h.route(mux, "POST "+pfx+"/admin/media/uploads/{id}/retry", lvlMedia, "admin-media", "Re-queue a failed upload", nil, h.mediaReady(h.adminRetryUpload))
		h.route(mux, "DELETE "+pfx+"/admin/media/uploads/{id}", lvlMedia, "admin-media", "Cancel an upload", nil, h.mediaReady(h.adminCancelUpload))
		h.route(mux, "GET "+pfx+"/admin/media/uploads/{id}/playback", lvlMedia, "admin-media", "Signed URL for a processed copy", nil, h.mediaReady(h.adminUploadPlayback))
	}
}
