package api

import (
	"net/http"

	"github.com/Teamthy/i-confess/internal/httpx"
	"github.com/Teamthy/i-confess/internal/legal"
)

// siteLegal serves the privacy policy or the terms of service as Markdown for
// the website's /privacy and /terms pages. Public: anyone deciding whether to
// sign up must be able to read them.
func (h *Handler) siteLegal(w http.ResponseWriter, r *http.Request) {
	doc, ok := legal.Get(r.PathValue("kind"))
	if !ok {
		writeCode(w, http.StatusNotFound, "LEGAL_NOT_FOUND", "no such policy")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	httpx.WriteJSON(w, http.StatusOK, doc)
}
