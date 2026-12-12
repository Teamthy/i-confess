package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Teamthy/i-confess/internal/audio"
	"github.com/Teamthy/i-confess/internal/auth"
	"github.com/Teamthy/i-confess/internal/content"
	"github.com/Teamthy/i-confess/internal/httpx"
	"github.com/Teamthy/i-confess/internal/models"
	"github.com/Teamthy/i-confess/internal/storage"
	"github.com/Teamthy/i-confess/internal/store"
)

// ---------- Admin: categories ----------

func (h *Handler) adminCreateCategory(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Slug        string `json:"slug"`
		Description string `json:"description"`
		Tagline     string `json:"tagline"`
		Icon        string `json:"icon"`
		Premium     bool   `json:"premium"`
		Status      string `json:"status"`
		SortOrder   int    `json:"sort_order"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" || req.Slug == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name and slug are required")
		return
	}
	if req.Status == "" {
		req.Status = string(content.StatusDraft)
	}
	if !content.Valid(req.Status) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid status")
		return
	}
	c := &models.Category{
		Name: req.Name, Slug: req.Slug, Description: req.Description, Tagline: req.Tagline, Icon: req.Icon,
		Premium: req.Premium, Status: req.Status, SortOrder: req.SortOrder,
	}
	if err := h.cont.CreateCategory(r.Context(), c); err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			httpx.WriteError(w, http.StatusConflict, "a category with this slug already exists")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "failed to create category")
		return
	}
	// The catalogue caches hold this list. Without this line the new category
	// is invisible to every reader - including this instance's own next
	// request - until the TTL expires. See cache_invalidation.go.
	h.invalidateCache(invalidationsForCategoryWrite()...)
	httpx.WriteJSON(w, http.StatusCreated, c)
}

func (h *Handler) adminListCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := h.cont.ListCategories(r.Context(), true)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to load categories")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, cats)
}

// ---------- Admin: confessions ----------

func (h *Handler) adminCreateConfession(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CategoryID  string                     `json:"category_id"`
		Title       string                     `json:"title"`
		ShortText   string                     `json:"short_text"`
		MediumText  string                     `json:"medium_text"`
		LongText    string                     `json:"long_text"`
		Description string                     `json:"description"`
		Tags        []string                   `json:"tags"`
		Intensity   int                        `json:"intensity"`
		Language    string                     `json:"language"`
		Status      string                     `json:"status"`
		Author      string                     `json:"author"`
		Variants    []models.ConfessionVariant `json:"variants"`
		Scriptures  []models.ScriptureRef      `json:"scriptures"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.CategoryID == "" || req.Title == "" {
		httpx.WriteError(w, http.StatusBadRequest, "category_id and title are required")
		return
	}
	if _, err := h.cont.CategoryByID(r.Context(), req.CategoryID); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "category not found")
		return
	}
	if req.Status == "" {
		req.Status = string(content.StatusDraft)
	}
	if !content.Valid(req.Status) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid status")
		return
	}
	if req.Language == "" {
		req.Language = "en"
	}
	if req.Intensity == 0 {
		req.Intensity = 1
	}
	c := &models.Confession{
		CategoryID: req.CategoryID, Title: req.Title, ShortText: req.ShortText,
		MediumText: req.MediumText, LongText: req.LongText, Description: req.Description,
		Tags: req.Tags, Intensity: req.Intensity, Language: req.Language, Status: req.Status,
		Author: req.Author, Variants: req.Variants, Scriptures: req.Scriptures,
	}
	if err := h.cont.CreateConfession(r.Context(), c); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to create confession")
		return
	}
	h.invalidateCache(invalidationsForConfessionWrite()...)
	httpx.WriteJSON(w, http.StatusCreated, c)
}

func (h *Handler) adminListConfessions(w http.ResponseWriter, r *http.Request) {
	confs, err := h.cont.ListConfessions(r.Context(), false)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to load confessions")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, confs)
}

func (h *Handler) adminGetConfession(w http.ResponseWriter, r *http.Request) {
	c, err := h.cont.ConfessionByID(r.Context(), r.PathValue("id"))
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "confession not found")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, c)
}

// adminUpdateConfessionStatus moves a confession along the editorial
// lifecycle. Until PHASE 31 this wrote no history, 500'd on a missing id, and
// reset published_at to NULL on any move other than into published - so
// unpublishing erased when the confession first went live, and
// content_moderation_history had no writer at all.
func (h *Handler) adminUpdateConfessionStatus(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || !content.Valid(req.Status) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid status")
		return
	}
	from, err := h.mod.UpdateConfessionStatusAudited(r.Context(), r.PathValue("id"), req.Status,
		actor(r), strings.TrimSpace(req.Reason))
	if errors.Is(err, store.ErrNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "confession not found")
		return
	}
	if errors.Is(err, content.ErrInvalidTransition) {
		httpx.WriteError(w, http.StatusConflict, "content lifecycle transition is not allowed")
		return
	}
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to update confession")
		return
	}
	// G-41: content_moderation_history records that a state moved; the
	// admin-wide sink records who moved it. The state the store read under its
	// lock decides the result, so the audit line cannot disagree with the
	// history row written by the same transaction.
	result := "ok"
	if from == req.Status {
		result = "unchanged"
	}
	h.recordAudit(r, "confession_status_"+req.Status, "confession", r.PathValue("id"),
		strings.TrimSpace(req.Reason), result)
	// This is the write that publishes and unpublishes content, so it is the
	// one the catalogue caches care about most: without it an unpublished
	// confession keeps being served from memory. See cache_invalidation.go.
	h.invalidateCache(invalidationsForConfessionWrite()...)
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": req.Status})
}

// validConfessionStatus lived here and was the source of the G-5 divergence:
// it accepted the eight documented states while the database constraint
// allowed five, so five of them failed at write time as a 500. The lifecycle
// in internal/content is now the single authority.

// ---------- Admin: voices ----------

func (h *Handler) adminCreateVoice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Type        string `json:"type"`
		Provider    string `json:"provider"`
		Gender      string `json:"gender"`
		Language    string `json:"language"`
		Premium     bool   `json:"premium"`
		Status      string `json:"status"`
		SampleURL   string `json:"sample_url"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name is required")
		return
	}
	if req.Type == "" {
		req.Type = "professional"
	}
	if req.Language == "" {
		req.Language = "en"
	}
	if req.Status == "" {
		req.Status = "active"
	}
	v := &models.Voice{
		Name: req.Name, Description: req.Description, Type: req.Type, Provider: req.Provider,
		Gender: req.Gender, Language: req.Language, Premium: req.Premium, Status: req.Status, SampleURL: req.SampleURL,
	}
	if err := h.audio.CreateVoice(r.Context(), v); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to create voice")
		return
	}
	h.invalidateCache(invalidationsForVoiceWrite()...)
	httpx.WriteJSON(w, http.StatusCreated, v)
}

func (h *Handler) adminListVoices(w http.ResponseWriter, r *http.Request) {
	voices, err := h.audio.ListVoices(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to load voices")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, voices)
}

// ---------- Admin: audio ----------

func (h *Handler) adminUpsertAudio(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ConfessionID    string `json:"confession_id"`
		VariantID       string `json:"variant_id"`
		VoiceID         string `json:"voice_id"`
		URL             string `json:"url"`
		DurationSeconds int    `json:"duration_seconds"`
		SizeBytes       int64  `json:"size_bytes"`
		Status          string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.ConfessionID == "" || req.VoiceID == "" || req.URL == "" {
		httpx.WriteError(w, http.StatusBadRequest, "confession_id, voice_id and url are required")
		return
	}
	if strings.HasPrefix(req.URL, "audio/") && !storage.GeneralMediaKey(req.URL) {
		httpx.WriteError(w, http.StatusBadRequest, "not an eligible catalog audio source")
		return
	}
	// Duration is measured when the bytes are reachable, and bounds-checked
	// when they are not.
	//
	// This endpoint records audio that already exists somewhere. When that
	// somewhere is our own object storage the key is downloadable, so the
	// duration is measured and the caller's figure is discarded: a number typed
	// into an admin form is a claim, and the session planner schedules every
	// queue item against duration_seconds. An external CDN URL cannot be read
	// from here, so its figure is range-checked instead - which still stops a
	// typo or a malicious value from putting an absurd number into the planner.
	duration := req.DurationSeconds
	sizeBytes := req.SizeBytes

	if h.signer != nil && storage.ValidKey(req.URL) {
		if data, err := h.signer.Download(r.Context(), req.URL); err == nil {
			if rep, err := audio.Inspect(data, ""); err == nil {
				duration = rep.DurationSeconds
				if sizeBytes <= 0 {
					sizeBytes = int64(rep.SizeBytes)
				}
			}
		}
		// A download or inspection failure is not fatal here: the asset may be
		// pending upload. The bounds check below is what actually gates it.
	}

	if duration < audio.MinDurationSeconds || duration > audio.MaxDurationSeconds {
		httpx.WriteError(w, http.StatusUnprocessableEntity, fmt.Sprintf(
			"duration_seconds must be between %d and %d, or the audio must be stored under a key this service can read so its duration can be measured",
			audio.MinDurationSeconds, audio.MaxDurationSeconds))
		return
	}

	if _, err := h.audio.VoiceByID(r.Context(), req.VoiceID); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "voice not found")
		return
	}
	if _, err := h.cont.ConfessionByID(r.Context(), req.ConfessionID); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "confession not found")
		return
	}
	a := &models.AudioAsset{
		ConfessionID: req.ConfessionID, VariantID: req.VariantID, VoiceID: req.VoiceID,
		URL: req.URL, DurationSeconds: duration, SizeBytes: sizeBytes, Status: req.Status,
	}
	if err := h.audio.UpsertAsset(r.Context(), a); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to save audio")
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, a)
}

// ---------- Admin: users ----------

func (h *Handler) adminSetRole(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID string `json:"user_id"`
		Role   string `json:"role"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil || !validRole(req.Role) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid role")
		return
	}
	if _, err := h.users.ByID(r.Context(), req.UserID); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "user not found")
		return
	}
	if err := h.users.SetAdminRole(r.Context(), req.UserID, req.Role); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to set role")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"user_id": req.UserID, "role": req.Role})
}

func validRole(s string) bool {
	if s == "" {
		return false
	}
	if _, ok := auth.SystemRoles[s]; ok {
		return true
	}
	if s == "admin" {
		return true
	}
	// Allow custom roles - they will be validated against DB in RBAC handlers
	// For legacy endpoint, only allow system roles
	return false
}

func (h *Handler) adminSetSubscription(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID string `json:"user_id"`
		Plan   string `json:"plan"`
		Status string `json:"status"`
	}
	if err := httpx.DecodeJSON(r, &req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Plan != "free" && req.Plan != "premium" {
		httpx.WriteError(w, http.StatusBadRequest, "plan must be free or premium")
		return
	}
	if req.Status == "" {
		req.Status = "active"
	}
	if err := h.users.SetSubscription(r.Context(), req.UserID, req.Plan, req.Status); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "failed to set subscription")
		return
	}
	h.recordAudit(r, "subscription_set", "user", req.UserID, "plan="+req.Plan+" status="+req.Status, "ok")
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"user_id": req.UserID, "plan": req.Plan, "status": req.Status})
}

// ---------- Admin: dashboard summary ----------

func (h *Handler) adminStats(w http.ResponseWriter, r *http.Request) {
	confs, _ := h.cont.ListConfessions(r.Context(), false)
	cats, _ := h.cont.ListCategories(r.Context(), true)
	voices, _ := h.audio.ListVoices(r.Context())
	published := 0
	for _, c := range confs {
		if c.Status == "published" {
			published++
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"categories":            len(cats),
		"confessions":           len(confs),
		"published":             published,
		"voices":                len(voices),
		"confessions_by_status": statusCounts(confs),
	})
}

func statusCounts(confs []models.Confession) map[string]int {
	m := map[string]int{}
	for _, c := range confs {
		m[c.Status]++
	}
	return m
}
