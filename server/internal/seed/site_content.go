package seed

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/Teamthy/i-confess/internal/db"
)

// EnsureSiteContent installs the website's editorial content (journal, FAQ,
// moments, moods, packs, curated category lists, ready sessions). It is idempotent and never overwrites a row
// that exists, so edits made in the database survive every deploy. It only
// needs SELECT and INSERT on site_content (ops/runtime-smoke-grants.sql).
// Category taglines are written by EnsureContent on insert, and backfilled
// for existing databases by migration 0042.
func EnsureSiteContent(ctx context.Context, conn *db.DB) (inserted int, err error) {
	type row struct {
		kind, slug string
		body       any
	}
	rows := make([]row, 0, 64)
	for _, a := range SiteArticles {
		rows = append(rows, row{"article", a.Slug, a})
	}
	for _, f := range SiteFAQs {
		rows = append(rows, row{"faq", f.Slug, f})
	}
	for _, m := range SiteMoments {
		rows = append(rows, row{"moment", m.Slug, m})
	}
	for _, m := range SiteMoods {
		rows = append(rows, row{"mood", m.Slug, m})
	}
	for _, p := range SitePacks {
		rows = append(rows, row{"pack", p.Slug, p})
	}
	for _, c := range SiteCurations {
		rows = append(rows, row{"curation", c.Slug, c})
	}
	for _, s := range SiteSessions() {
		rows = append(rows, row{"session", s.Slug, s})
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	position := map[string]int{}
	for _, r := range rows {
		position[r.kind]++
		body, err := json.Marshal(r.body)
		if err != nil {
			return inserted, fmt.Errorf("site content %s/%s: %w", r.kind, r.slug, err)
		}
		res, err := conn.ExecContext(ctx,
			`INSERT INTO site_content (kind, slug, position, body, published, created_at, updated_at)
			 VALUES (?, ?, ?, ?::jsonb, TRUE, ?, ?)
			 ON CONFLICT (kind, slug) DO NOTHING`,
			r.kind, r.slug, position[r.kind], string(body), now, now)
		if err != nil {
			return inserted, fmt.Errorf("site content %s/%s: %w", r.kind, r.slug, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			inserted++
		}
	}
	return inserted, nil
}
