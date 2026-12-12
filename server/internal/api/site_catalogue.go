package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Teamthy/i-confess/internal/bible"
	"github.com/Teamthy/i-confess/internal/billing"
	"github.com/Teamthy/i-confess/internal/engine"
	"github.com/Teamthy/i-confess/internal/httpx"
	"github.com/Teamthy/i-confess/internal/models"
	"github.com/Teamthy/i-confess/internal/paystack"
)

// The site catalogue is everything the website shows as content, in one
// public response: categories, the published confession library, voices,
// subscription plans, and the editorial content (journal, FAQ, Explore rails,
// featured sessions) from site_content.
//
// It exists so that no client bundles its own copy of any of it. The web
// fetches it once per page render (cached for a minute) and shows an honest
// "content unavailable" state when it cannot, rather than falling back to a
// stale copy that the editors never released.

type siteArticle struct {
	Slug        string   `json:"slug"`
	Category    string   `json:"category"`
	Title       string   `json:"title"`
	Excerpt     string   `json:"excerpt"`
	Author      string   `json:"author"`
	Date        string   `json:"date"`
	ReadingTime string   `json:"reading_time"`
	Body        []string `json:"body"`
}

type siteFAQ struct {
	Slug     string `json:"slug"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type siteRail struct {
	Slug        string   `json:"slug"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Icon        string   `json:"icon,omitempty"`
	Categories  []string `json:"categories"`
}

type siteSession struct {
	Slug        string `json:"slug"`
	Category    string `json:"category"`
	Minutes     int    `json:"minutes"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Featured    bool   `json:"featured"`
}

type siteCategory struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Tagline     string `json:"tagline"`
	Icon        string `json:"icon"`
	Premium     bool   `json:"premium"`
}

type siteVoice struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Gender      string `json:"gender"`
	Language    string `json:"language"`
	Premium     bool   `json:"premium"`
	Status      string `json:"status"`
	Playable    bool   `json:"playable"`
}

type siteCatalogue struct {
	Categories  []siteCategory           `json:"categories"`
	Confessions []libraryEntry           `json:"confessions"`
	Voices      []siteVoice              `json:"voices"`
	Plans       []billing.Plan           `json:"plans"`
	WebCheckout []paystack.CheckoutOffer `json:"web_checkout"`
	Articles    []siteArticle            `json:"articles"`
	FAQs        []siteFAQ                `json:"faqs"`
	Moments     []siteRail               `json:"moments"`
	Moods       []siteRail               `json:"moods"`
	Packs       []siteRail               `json:"packs"`
	Sessions    []siteSession            `json:"sessions"`
	// Curations are named category lists, keyed by slug
	// (daily-morning, daily-evening, starter-interests).
	Curations map[string][]string `json:"curations"`
}

// siteCatalogueHandler serves GET /site/catalogue.
func (h *Handler) siteCatalogueHandler(w http.ResponseWriter, r *http.Request) {
	cat, err := h.siteCatalogue(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60, stale-while-revalidate=300")
	httpx.WriteJSON(w, http.StatusOK, cat)
}

func (h *Handler) siteCatalogue(ctx context.Context) (*siteCatalogue, error) {
	out := &siteCatalogue{
		Categories: []siteCategory{}, Voices: []siteVoice{},
		Articles: []siteArticle{}, FAQs: []siteFAQ{}, Moments: []siteRail{}, Moods: []siteRail{}, Packs: []siteRail{}, Sessions: []siteSession{},
		Curations: map[string][]string{},
	}
	cats, err := h.cont.ListCategories(ctx, false)
	if err != nil {
		return nil, errors.New("failed to load categories")
	}
	for _, c := range cats {
		out.Categories = append(out.Categories, siteCategory{ID: c.ID, Name: c.Name, Slug: c.Slug, Description: c.Description, Tagline: c.Tagline, Icon: c.Icon, Premium: c.Premium})
	}
	if out.Confessions, err = h.libraryEntries(ctx); err != nil {
		return nil, err
	}
	voices, err := h.audio.ListVoices(ctx)
	if err != nil {
		return nil, errors.New("failed to load voices")
	}
	h.enrichVoiceSamples(ctx, voices)
	for _, v := range voices {
		out.Voices = append(out.Voices, publicVoice(v))
	}
	out.Plans = h.catalogue(ctx)
	out.WebCheckout = nonNilOffers(h.webCheckoutOffers(ctx))

	rows, err := h.db.QueryContext(ctx,
		`SELECT kind, body::text FROM site_content
		 WHERE published AND deleted_at IS NULL
		 ORDER BY kind, position, slug`)
	if err != nil {
		return nil, errors.New("failed to load site content")
	}
	defer rows.Close()
	for rows.Next() {
		var kind, body string
		if err := rows.Scan(&kind, &body); err != nil {
			return nil, errors.New("failed to load site content")
		}
		// A row whose body does not match its kind is skipped rather than
		// served half-filled; the table is editable outside the code.
		switch kind {
		case "article":
			var a siteArticle
			if json.Unmarshal([]byte(body), &a) == nil && a.Slug != "" && a.Title != "" {
				out.Articles = append(out.Articles, a)
			}
		case "faq":
			var f siteFAQ
			if json.Unmarshal([]byte(body), &f) == nil && f.Question != "" && f.Answer != "" {
				out.FAQs = append(out.FAQs, f)
			}
		case "moment", "mood", "pack":
			var rl siteRail
			if json.Unmarshal([]byte(body), &rl) == nil && rl.Slug != "" && rl.Title != "" {
				switch kind {
				case "moment":
					out.Moments = append(out.Moments, rl)
				case "mood":
					out.Moods = append(out.Moods, rl)
				default:
					out.Packs = append(out.Packs, rl)
				}
			}
		case "curation":
			var c struct {
				Slug       string   `json:"slug"`
				Categories []string `json:"categories"`
			}
			if json.Unmarshal([]byte(body), &c) == nil && c.Slug != "" && len(c.Categories) > 0 {
				out.Curations[c.Slug] = c.Categories
			}
		case "session":
			var s siteSession
			if json.Unmarshal([]byte(body), &s) == nil && s.Slug != "" && s.Minutes > 0 && s.Category != "" {
				out.Sessions = append(out.Sessions, s)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, errors.New("failed to load site content")
	}
	return out, nil
}

// publicVoice is the catalogue view of a voice. Signed sample links are left
// to GET /voices, which is not cached for a minute by page renders.
func publicVoice(v models.Voice) siteVoice {
	return siteVoice{
		ID: v.ID, Slug: confessionSlug(v.Name), Name: v.Name, Description: v.Description, Type: v.Type,
		Gender: v.Gender, Language: v.Language, Premium: v.Premium, Status: v.Status, Playable: v.Playable,
	}
}

// bibleRegistry serves GET /v1/bible/registry: every edition the platform has
// reviewed, with source file, digest and licence. The web used to bundle
// this as web/lib/versions.json.
func (h *Handler) bibleRegistry(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=3600, stale-while-revalidate=86400")
	httpx.WriteJSON(w, http.StatusOK, bible.PublishedRegistry())
}

type sessionPreset struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Seconds int    `json:"seconds"`
}

type sessionStrategy struct {
	Name     string `json:"name"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
}

// strategyCopy is how the builder describes each strategy to a listener.
// It paraphrases the engine's own documentation of each invariant.
var strategyCopy = map[engine.Strategy][2]string{
	engine.StrategyBalanced: {"Balanced", "The closest fit, never more than one confession over. The default."},
	engine.StrategyExact:    {"Exact", "Land precisely on the length or refuse. For rituals where the length is the point."},
	engine.StrategyClosest:  {"Closest", "Minimise the difference, in either direction."},
	engine.StrategyUnder:    {"Under", "Never run long. For a commute or a hard stop."},
	engine.StrategyOver:     {"Over", "Cover the full length, even if it runs a little past."},
}

// sessionOptions serves GET /sessions/options: the builder's duration ladder,
// strategies and limits, straight from the engine, so no client keeps its
// own copy that can disagree with what POST /sessions accepts.
func (h *Handler) sessionOptions(w http.ResponseWriter, r *http.Request) {
	presets := []sessionPreset{}
	for _, p := range engine.Presets() {
		if p.Custom {
			continue
		}
		presets = append(presets, sessionPreset{Name: p.Name, Label: p.Label, Seconds: p.Seconds})
	}
	strategies := []sessionStrategy{}
	for _, s := range engine.Strategies() {
		c := strategyCopy[s]
		strategies = append(strategies, sessionStrategy{Name: string(s), Title: c[0], Subtitle: c[1]})
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"presets":          presets,
		"strategies":       strategies,
		"default_strategy": string(engine.DefaultStrategy),
		"min_seconds":      60,
		"max_seconds":      3 * 3600,
	})
}
