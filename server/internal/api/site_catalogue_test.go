package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Teamthy/i-confess/internal/engine"
	"github.com/Teamthy/i-confess/internal/seed"
)

func getPublicJSON(t *testing.T, a *authHarness, path string, out any) {
	t.Helper()
	req := httptest.NewRequest("GET", path, nil)
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d: %s", path, rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
		t.Fatalf("GET %s: decode: %v", path, err)
	}
}

// The site catalogue is the website's only source of content. It must carry
// the canonical library and every editorial kind, publicly, without a token.
func TestSiteCatalogueServesEverythingTheWebsiteShows(t *testing.T) {
	a := newAuthHarness(t)
	ctx := context.Background()
	if _, _, err := seed.EnsureContent(ctx, a.db); err != nil {
		t.Fatal(err)
	}
	if _, err := seed.EnsureSiteContent(ctx, a.db); err != nil {
		t.Fatal(err)
	}

	var cat siteCatalogue
	getPublicJSON(t, a, "/site/catalogue", &cat)

	if len(cat.Categories) != len(seed.CanonicalCategories) {
		t.Errorf("categories = %d, want %d", len(cat.Categories), len(seed.CanonicalCategories))
	}
	for _, c := range cat.Categories {
		if c.Tagline == "" {
			t.Errorf("category %s has no tagline", c.Slug)
		}
	}
	if len(cat.Confessions) == 0 {
		t.Error("no confessions in the catalogue")
	}
	if len(cat.Voices) == 0 {
		t.Error("no voices in the catalogue")
	}
	if len(cat.Plans) == 0 {
		t.Error("no plans in the catalogue")
	}
	if cat.WebCheckout == nil {
		t.Error("web_checkout must be an empty list, not null")
	}
	if len(cat.Articles) != len(seed.SiteArticles) || len(cat.FAQs) != len(seed.SiteFAQs) ||
		len(cat.Moments) != len(seed.SiteMoments) || len(cat.Moods) != len(seed.SiteMoods) || len(cat.Packs) != len(seed.SitePacks) ||
		len(cat.Sessions) != len(seed.SiteSessions()) {
		t.Errorf("editorial counts: articles %d faqs %d moments %d packs %d sessions %d",
			len(cat.Articles), len(cat.FAQs), len(cat.Moments), len(cat.Packs), len(cat.Sessions))
	}
	if len(cat.Curations) != len(seed.SiteCurations) {
		t.Errorf("curations = %d, want %d", len(cat.Curations), len(seed.SiteCurations))
	}
	for slug, cats := range cat.Curations {
		for _, c := range cats {
			if !containsCategory(cat.Categories, c) {
				t.Errorf("curation %s names unknown category %s", slug, c)
			}
		}
	}
	// Seed order is page order.
	if len(cat.Articles) > 0 && cat.Articles[0].Slug != seed.SiteArticles[0].Slug {
		t.Errorf("first article = %s, want %s", cat.Articles[0].Slug, seed.SiteArticles[0].Slug)
	}
	// Every rail and featured session names a published category.
	known := map[string]bool{}
	for _, c := range cat.Categories {
		known[c.Slug] = true
	}
	for _, r := range append(append(append([]siteRail{}, cat.Moments...), cat.Moods...), cat.Packs...) {
		for _, s := range r.Categories {
			if !known[s] {
				t.Errorf("rail %s names unknown category %s", r.Slug, s)
			}
		}
	}
	for _, s := range cat.Sessions {
		if !known[s.Category] {
			t.Errorf("session %s names unknown category %s", s.Slug, s.Category)
		}
	}
}

// EnsureSiteContent runs on every boot. It must never overwrite an edit, and
// an unpublished row must leave the public catalogue.
func TestEnsureSiteContentKeepsEditsAndHonoursUnpublish(t *testing.T) {
	a := newAuthHarness(t)
	ctx := context.Background()
	if _, _, err := seed.EnsureContent(ctx, a.db); err != nil {
		t.Fatal(err)
	}
	first, err := seed.EnsureSiteContent(ctx, a.db)
	if err != nil || first == 0 {
		t.Fatalf("first ensure: %d %v", first, err)
	}
	slug := seed.SiteFAQs[0].Slug
	if _, err := a.db.ExecContext(ctx,
		`UPDATE site_content SET body = jsonb_set(body, '{answer}', '"Edited by an editor."') WHERE kind='faq' AND slug=?`, slug); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.ExecContext(ctx,
		`UPDATE site_content SET published = FALSE WHERE kind='article' AND slug=?`, seed.SiteArticles[0].Slug); err != nil {
		t.Fatal(err)
	}
	if again, err := seed.EnsureSiteContent(ctx, a.db); err != nil || again != 0 {
		t.Fatalf("second ensure inserted %d rows (err %v), want 0", again, err)
	}

	var cat siteCatalogue
	getPublicJSON(t, a, "/site/catalogue", &cat)
	if cat.FAQs[0].Answer != "Edited by an editor." {
		t.Errorf("edit was overwritten: %q", cat.FAQs[0].Answer)
	}
	for _, art := range cat.Articles {
		if art.Slug == seed.SiteArticles[0].Slug {
			t.Error("unpublished article is still served")
		}
	}
}

// The builder options are the engine's, so a client cannot offer a length or
// strategy that POST /sessions would refuse.
func TestSessionOptionsMatchTheEngine(t *testing.T) {
	a := newAuthHarness(t)
	var out struct {
		Presets []struct {
			Name    string `json:"name"`
			Seconds int    `json:"seconds"`
		} `json:"presets"`
		Strategies []struct {
			Name, Title, Subtitle string
		} `json:"strategies"`
		DefaultStrategy string `json:"default_strategy"`
		MinSeconds      int    `json:"min_seconds"`
		MaxSeconds      int    `json:"max_seconds"`
	}
	getPublicJSON(t, a, "/sessions/options", &out)
	if len(out.Presets) == 0 {
		t.Fatal("no presets")
	}
	for _, p := range out.Presets {
		if secs, ok := engine.PresetFor(p.Name); !ok || secs != p.Seconds {
			t.Errorf("preset %s=%d is not what the engine resolves (%d, %v)", p.Name, p.Seconds, secs, ok)
		}
	}
	if len(out.Strategies) != len(engine.Strategies()) {
		t.Errorf("strategies = %d, want %d", len(out.Strategies), len(engine.Strategies()))
	}
	for _, s := range out.Strategies {
		if !engine.IsValidStrategy(s.Name) || s.Title == "" || s.Subtitle == "" {
			t.Errorf("strategy %+v is invalid or undescribed", s)
		}
	}
	if out.DefaultStrategy != string(engine.DefaultStrategy) || out.MinSeconds != 60 || out.MaxSeconds != 3*3600 {
		t.Errorf("limits: %+v", out)
	}
}

// The reviewed Bible registry is served, not bundled.
func TestBibleRegistryIsServed(t *testing.T) {
	a := newAuthHarness(t)
	for _, path := range []string{"/v1/bible/registry", "/bible/registry"} {
		var reg struct {
			VersionCount int              `json:"version_count"`
			Versions     []map[string]any `json:"versions"`
		}
		getPublicJSON(t, a, path, &reg)
		if reg.VersionCount == 0 || reg.VersionCount != len(reg.Versions) {
			t.Errorf("%s: version_count %d, versions %d", path, reg.VersionCount, len(reg.Versions))
		}
	}
}

func containsCategory(cats []siteCategory, slug string) bool {
	for _, c := range cats {
		if c.Slug == slug {
			return true
		}
	}
	return false
}
