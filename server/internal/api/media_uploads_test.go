package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Teamthy/i-confess/internal/mediaupload"
	"github.com/Teamthy/i-confess/internal/storage"
)

// mediaHarness is the voice platform harness with direct uploads switched on
// over local storage (the same contract R2 serves in production).
type mediaHarness struct {
	*voicePlatformHarness
	r http.Handler
}

func newMediaHarness(t *testing.T, tools mediaupload.Tools) *mediaHarness {
	t.Helper()
	vh := newVoicePlatformHarness(t)
	local := vh.store.(*storage.LocalStorage)
	vh.h.SetMediaUploads(vh.store, tools, 0)
	vh.h.SetMediaUploadHandler(local.UploadHandler())
	mh := &mediaHarness{voicePlatformHarness: vh, r: vh.h.Routes()}
	vh.router = mh.r
	return mh
}

func (m *mediaHarness) roleToken(t *testing.T, role string) string {
	t.Helper()
	email := strings.ReplaceAll(role, "_", "-") + "@media.test"
	body, _ := json.Marshal(map[string]string{"email": email, "password": "a-strong-enough-passphrase", "display_name": role, "timezone": "UTC"})
	w := httptest.NewRecorder()
	m.r.ServeHTTP(w, httptest.NewRequest("POST", "/auth/register", bytes.NewReader(body)))
	var reg struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &reg)
	if err := m.h.users.SetAdminRole(context.Background(), reg.User.ID, role); err != nil {
		t.Fatal(err)
	}
	body, _ = json.Marshal(map[string]string{"email": email, "password": "a-strong-enough-passphrase"})
	w = httptest.NewRecorder()
	m.r.ServeHTTP(w, httptest.NewRequest("POST", "/auth/login", bytes.NewReader(body)))
	var login struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &login)
	return login.Token
}

// send runs a whole browser-side upload: start, sign, PUT every part, complete.
func (m *mediaHarness) send(t *testing.T, tok string, start map[string]any, data []byte) map[string]any {
	t.Helper()
	start["size"] = len(data)
	up := m.must(t, 201, "POST", "/v1/admin/media/uploads", start, tok)["upload"].(map[string]any)
	id := up["id"].(string)
	n := int(up["partCount"].(float64))
	ps := int(up["partSize"].(float64))
	nums := []int{}
	for i := 1; i <= n; i++ {
		nums = append(nums, i)
	}
	urls := m.must(t, 200, "POST", "/v1/admin/media/uploads/"+id+"/parts", map[string]any{"parts": nums}, tok)["urls"].(map[string]any)
	parts := []map[string]any{}
	for i := 1; i <= n; i++ {
		end := i * ps
		if end > len(data) {
			end = len(data)
		}
		w := httptest.NewRecorder()
		m.r.ServeHTTP(w, httptest.NewRequest("PUT", urls[fmt.Sprint(i)].(string), bytes.NewReader(data[(i-1)*ps:end])))
		if w.Code != 200 {
			t.Fatalf("part %d: %d %s", i, w.Code, w.Body.String())
		}
		parts = append(parts, map[string]any{"number": i, "etag": w.Header().Get("ETag")})
	}
	m.must(t, 202, "POST", "/v1/admin/media/uploads/"+id+"/complete", map[string]any{"parts": parts}, tok)
	return up
}

func (m *mediaHarness) process(t *testing.T, tok, id string) map[string]any {
	t.Helper()
	_ = m.queue.ProcessNext(context.Background())
	return m.must(t, 200, "GET", "/v1/admin/media/uploads/"+id, nil, tok)["upload"].(map[string]any)
}

func stepStatus(up map[string]any) map[string]string {
	out := map[string]string{}
	for _, s := range up["steps"].([]any) {
		st := s.(map[string]any)
		out[st["name"].(string)] = st["status"].(string)
	}
	return out
}

func testWAV(seconds int) []byte {
	pcm := make([]byte, 16000*2*seconds)
	for i := range pcm {
		pcm[i] = byte(i * 7)
	}
	var b bytes.Buffer
	b.WriteString("RIFF")
	b.Write([]byte{0, 0, 0, 0})
	b.WriteString("WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00data")
	n := len(pcm)
	b.Write([]byte{byte(n), byte(n >> 8), byte(n >> 16), byte(n >> 24)})
	b.Write(pcm)
	return b.Bytes()
}

func TestMediaUploadAudioEndToEnd(t *testing.T) {
	m := newMediaHarness(t, mediaupload.Tools{}) // the no-ffmpeg host path
	tok := m.roleToken(t, "content_admin")
	cfg := m.must(t, 200, "GET", "/v1/admin/media/config", nil, tok)
	if cfg["mode"] != "api" {
		t.Fatalf("local storage should upload through the API stand-in, got %v", cfg["mode"])
	}
	data := testWAV(3) // ~96 KB; force several parts below
	sum := sha256.Sum256(data)
	up := m.send(t, tok, map[string]any{"purpose": "audio", "filename": "tone.wav", "sha256": hex.EncodeToString(sum[:]),
		"metadata": map[string]string{"title": "Tone", "rightsDocumentId": "dropped: not an audio field"}}, data)
	got := m.process(t, tok, up["id"].(string))
	if got["status"] != "ready" || got["sha256"] != hex.EncodeToString(sum[:]) {
		t.Fatalf("upload %v", got)
	}
	st := stepStatus(got)
	if st["upload"] != "done" || st["verify"] != "done" || st["probe"] != "skipped" || st["transcode"] != "skipped" || st["publish"] != "done" {
		t.Fatalf("steps %v", st)
	}
	if md := got["metadata"].(map[string]any); md["rightsDocumentId"] != nil {
		t.Fatal("kept a metadata field the purpose does not define")
	}
	pb := m.must(t, 200, "GET", "/v1/admin/media/uploads/"+up["id"].(string)+"/playback", nil, tok)
	if !strings.HasPrefix(pb["url"].(string), "/media/media/audio/") {
		t.Fatalf("playback url %v", pb["url"])
	}
	list := m.must(t, 200, "GET", "/v1/admin/media/uploads?status=ready", nil, tok)
	if len(list["uploads"].([]any)) != 1 {
		t.Fatalf("queue %v", list)
	}
}

func TestMediaUploadRefusals(t *testing.T) {
	m := newMediaHarness(t, mediaupload.Tools{})
	tok := m.roleToken(t, "content_admin")
	// Format and size are checked before any bytes move.
	m.must(t, 400, "POST", "/v1/admin/media/uploads", map[string]any{"purpose": "audio", "filename": "x.exe", "size": 10}, tok)
	m.must(t, 400, "POST", "/v1/admin/media/uploads", map[string]any{"purpose": "image", "filename": "x.png", "size": 26 << 20}, tok)
	// Voice source media is the voice team's.
	m.must(t, 403, "POST", "/v1/admin/media/uploads", map[string]any{"purpose": "voice_recording", "filename": "s.mp4", "size": 10}, tok)
	// A listener cannot reach the routes at all.
	m.must(t, 403, "GET", "/v1/admin/media/config", nil, m.freeTok)

	// Bytes that are not what the name says fail permanently; a retry fails
	// the same way and can be removed.
	junk := bytes.Repeat([]byte{0x42}, 5000)
	up := m.send(t, tok, map[string]any{"purpose": "audio", "filename": "fake.wav"}, junk)
	got := m.process(t, tok, up["id"].(string))
	if got["status"] != "failed" || !strings.Contains(got["error"].(string), "do not match") {
		t.Fatalf("mislabelled upload: %v", got)
	}
	m.must(t, 202, "POST", "/v1/admin/media/uploads/"+up["id"].(string)+"/retry", nil, tok)
	if got = m.process(t, tok, up["id"].(string)); got["status"] != "failed" {
		t.Fatalf("retry: %v", got["status"])
	}
	m.must(t, 200, "DELETE", "/v1/admin/media/uploads/"+up["id"].(string), nil, tok)
	m.must(t, 409, "POST", "/v1/admin/media/uploads/"+up["id"].(string)+"/parts", map[string]any{"parts": []int{1}}, tok)
}

func TestMediaUploadVoiceRecordingRegistersAndFeeds(t *testing.T) {
	m := newMediaHarness(t, mediaupload.Tools{})
	voiceID := m.onboard(t)
	start := func(meta map[string]string) map[string]any {
		return map[string]any{"purpose": "voice_recording", "filename": "sermon.wav", "voiceId": voiceID, "metadata": meta}
	}
	good := map[string]string{"title": "Sunday sermon", "rightsDocumentId": m.docID, "sourceType": "upload",
		"processingPermission": "true", "sourceAttestation": "true"}

	// Rights fields are checked before the upload opens.
	noAttest := map[string]string{}
	for k, v := range good {
		noAttest[k] = v
	}
	delete(noAttest, "sourceAttestation")
	start1 := start(noAttest)
	start1["size"] = 100
	m.must(t, 400, "POST", "/v1/admin/media/uploads", start1, m.admin)
	wrongDoc := start(map[string]string{"title": "x", "rightsDocumentId": "nope", "sourceType": "upload", "sourceAttestation": "true"})
	wrongDoc["size"] = 100
	m.must(t, 400, "POST", "/v1/admin/media/uploads", wrongDoc, m.admin)

	up := m.send(t, m.admin, start(good), testWAV(1))
	got := m.process(t, m.admin, up["id"].(string))
	if got["status"] != "ready" || !strings.HasPrefix(fmt.Sprint(got["resultRef"]), "rec_") {
		t.Fatalf("voice upload: %v", got)
	}
	recs := m.must(t, 200, "GET", "/v1/admin/voices/"+voiceID+"/recordings", nil, m.admin)["recordings"].([]any)
	if len(recs) != 1 || recs[0].(map[string]any)["title"] != "Sunday sermon" {
		t.Fatalf("recordings %v", recs)
	}
	// The feeder engine has an intake run for it.
	runs, err := m.h.vplat.LatestIntakeRun(context.Background(), got["resultRef"].(string))
	if err != nil || runs == nil {
		t.Fatalf("no feeder intake run: %v", err)
	}
	// The same file again is refused at publish (same SHA-256 for the voice).
	dup := m.send(t, m.admin, start(good), testWAV(1))
	if got := m.process(t, m.admin, dup["id"].(string)); got["status"] != "failed" || !strings.Contains(got["error"].(string), "already registered") {
		t.Fatalf("duplicate: %v", got)
	}
	// Suspending the voice mid-upload stops publication.
	pending := m.send(t, m.admin, start(good), testWAV(2))
	m.must(t, 200, "POST", "/v1/admin/voices/"+voiceID+"/suspend", map[string]any{"reason": "dispute"}, m.admin)
	if got := m.process(t, m.admin, pending["id"].(string)); got["status"] != "failed" || !strings.Contains(got["error"].(string), "rights") {
		t.Fatalf("suspended voice published: %v", got)
	}
}

func TestMediaUploadRightsDocumentIsFiledWithServerChecksum(t *testing.T) {
	m := newMediaHarness(t, mediaupload.Tools{})
	voiceID := m.onboard(t)
	pdf := []byte("%PDF-1.4\n1 0 obj<<>>endobj\n%%EOF\n")
	sum := sha256.Sum256(pdf)
	up := m.send(t, m.admin, map[string]any{"purpose": "rights_document", "filename": "licence.pdf", "voiceId": voiceID,
		"metadata": map[string]string{"title": "Amendment 1", "documentType": "amendment"}}, pdf)
	if got := m.process(t, m.admin, up["id"].(string)); got["status"] != "ready" {
		t.Fatalf("rights document: %v", got)
	}
	docs := m.must(t, 200, "GET", "/v1/admin/voices/"+voiceID+"/rights-documents", nil, m.admin)["documents"].([]any)
	found := false
	for _, d := range docs {
		dm := d.(map[string]any)
		found = found || (dm["title"] == "Amendment 1" && dm["sha256"] == hex.EncodeToString(sum[:]) && dm["documentType"] == "amendment")
	}
	if !found {
		t.Fatalf("documents %v", docs)
	}
}
