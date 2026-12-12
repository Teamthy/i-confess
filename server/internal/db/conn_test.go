package db

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

// The tests in this file run against a real PostgreSQL server. They are the
// only evidence that Rebind produces SQL PostgreSQL actually accepts: the unit
// tests in rebind_test.go check the string transformation, and a transformation
// can be internally consistent and still be wrong in a way only the server can
// detect.
//
// TEST_DATABASE_URL must point at a server the caller may create and drop
// databases on. When it is unset the tests skip rather than pass, so a green
// suite never silently means "PostgreSQL was never exercised".

func testDatabaseURL(t *testing.T) string {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set - PostgreSQL integration test skipped")
	}
	return url
}

// newTestDB creates a throwaway database with the canonical schema loaded, and
// registers cleanup. A fresh database per test is slower than truncating shared
// tables, but it makes the tests independent and means a failure in one cannot
// be caused by residue from another.
func newTestDB(t *testing.T) *DB {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	admin, err := sql.Open("postgres", testDatabaseURL(t))
	if err != nil {
		t.Fatalf("open admin connection: %v", err)
	}
	defer admin.Close()

	name := fmt.Sprintf("iconfess_dbtest_%d_%d", os.Getpid(), time.Now().UnixNano())
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create test database: %v", err)
	}
	t.Cleanup(func() {
		_ = admin.Close()
		a2, err := sql.Open("postgres", testDatabaseURL(t))
		if err == nil {
			_, _ = a2.Exec("DROP DATABASE IF EXISTS " + name)
			_ = a2.Close()
		}
	})

	raw, err := sql.Open("postgres", replaceDatabaseName(testDatabaseURL(t), name))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { _ = raw.Close() })

	if err := raw.PingContext(ctx); err != nil {
		t.Fatalf("ping test database: %v", err)
	}
	if err := InitSchema(raw, SchemaPostgresSQL); err != nil {
		t.Fatalf("load postgres schema: %v", err)
	}
	return NewDB(raw)
}

// replaceDatabaseName swaps the dbname in a lib/pq connection string.
func replaceDatabaseName(url, name string) string {
	if strings.Contains(url, "dbname=") {
		parts := strings.Fields(url)
		for i, p := range parts {
			if strings.HasPrefix(p, "dbname=") {
				parts[i] = "dbname=" + name
			}
		}
		return strings.Join(parts, " ")
	}
	return url + " dbname=" + name
}

// TestPostgresSchemaLoads is the phase gate for the canonical schema: every
// table present, every foreign key resolvable, seed rows applied.
//
// The count is asserted rather than merely logged so that a migration which
// silently fails to apply is caught here instead of by whatever query reaches
// the missing table first. It moves by one with each new table - 0011 added
// store_notifications, the ledger of store notifications applied to
// subscriptions (IC-003, PR B); 0034 added trial_day_sessions (G-48);
// 0018 added trial_day_completions and
// analytics_events, the measured trial journey and the persisted funnel
// events (PHASE 41); 0019 added user_blocks and moderation_appeals, the
// listener's self-service boundary and the answer to a moderation decision
// (PHASE 42); 0020 added bible_versions, bible_verses, verse_highlights and
// verse_bookmarks, the imported Scripture, its registry and the two marks a
// reader can leave on a verse. 0021–0022 add the provenance, review, plans,
// offline, audio and private study tables with their owner/translation FKs;
// 0024 adds the three RBAC tables and two user/role foreign keys.
func TestPostgresSchemaLoads(t *testing.T) {
	ctx := context.Background()
	d := newTestDB(t)

	var tables int
	if err := d.QueryRowContext(ctx,
		`SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public'`).Scan(&tables); err != nil {
		t.Fatalf("count tables: %v", err)
	}
	// 119 since migration 0032 dropped voice_licenses, the never-read orphan
	// that made a third rights model look possible (VE-002); 124 after
	// 0034-0039 (trial_day_sessions, newsletter_subscriptions,
	// contact_messages, journal_entries, memory_verses). Checked against a
	// real PostgreSQL on 2026-12-10: the 129/165 that briefly replaced this
	// was counted by hand and never run. 127 after 0040 (voice_profiles,
	// voice_feeder_runs, voice_feeder_events: the minister voice feeder engine);
	// 128 after 0041 (billing_checkouts); 134 after 0042 (consistency_settings,
	// consistency_tiers, consistency_profiles, consistency_days,
	// consistency_category_days, consistency_rewards); 135 after 0043
	// (site_content); 136 after 0044 (password_blocklist); 137 after 0045
	// (mfa_trusted_devices); 138 after 0047 (media_uploads).
	if tables != 138 {
		t.Errorf("expected 138 tables, got %d", tables)
	}

	var fks int
	if err := d.QueryRowContext(ctx,
		`SELECT count(*) FROM information_schema.table_constraints
		 WHERE constraint_type = 'FOREIGN KEY' AND table_schema = 'public'`).Scan(&fks); err != nil {
		t.Fatalf("count foreign keys: %v", err)
	}
	// 164 after 0040: voice_profiles.voice_id, voice_feeder_runs.voice_id and
	// .profile_id, voice_feeder_events.run_id. 165 after 0041:
	// billing_checkouts.user_id. 169 after 0042: user_id on consistency_profiles,
	// consistency_days, consistency_category_days and consistency_rewards.
	// 170 after 0045: mfa_trusted_devices.user_id. 171 after 0047:
	// media_uploads.voice_id.
	if fks != 171 {
		t.Errorf("expected 171 foreign keys, got %d", fks)
	}

	var flags int
	if err := d.QueryRowContext(ctx, `SELECT count(*) FROM feature_flags`).Scan(&flags); err != nil {
		t.Fatalf("count feature_flags: %v", err)
	}
	if flags == 0 {
		t.Error("feature_flags seed rows did not load")
	}
}

// TestRebindRoundTrip proves the placeholders survive a real round trip: write
// with '?' parameters, read them back, and confirm the values landed in the
// right columns.
func TestRebindRoundTrip(t *testing.T) {
	ctx := context.Background()
	d := newTestDB(t)

	const id = "rebind-test-user"
	if _, err := d.ExecContext(ctx,
		`INSERT INTO users (id, email, password_hash, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?)`,
		id, "rebind@example.com", "hash", "2026-09-06T00:00:00Z", "2026-09-06T00:00:00Z"); err != nil {
		t.Fatalf("insert with ? placeholders: %v", err)
	}

	var email, hash string
	if err := d.QueryRowContext(ctx,
		`SELECT email, password_hash FROM users WHERE id = ?`, id).Scan(&email, &hash); err != nil {
		t.Fatalf("select with ? placeholder: %v", err)
	}
	if email != "rebind@example.com" || hash != "hash" {
		t.Errorf("round trip mismatch: email=%q hash=%q", email, hash)
	}

	// A QueryContext with several parameters, to confirm ordering rather than
	// just presence.
	rows, err := d.QueryContext(ctx,
		`SELECT id FROM users WHERE email = ? AND password_hash = ?`,
		"rebind@example.com", "hash")
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer rows.Close()
	var got string
	if !rows.Next() {
		t.Fatal("expected one row")
	}
	if err := rows.Scan(&got); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if got != id {
		t.Errorf("got id %q, want %q", got, id)
	}
}

// TestRebindWithLiteralQuestionMark is the end-to-end form of the property
// TestRebindDoesNotShiftNumbering checks on the string: a '?' inside a quoted
// value must not steal a parameter number. Against a real server the failure
// mode is a bind error or wrong data, so this is worth verifying for real.
func TestRebindWithLiteralQuestionMark(t *testing.T) {
	ctx := context.Background()
	d := newTestDB(t)

	const id = "literal-test-user"
	if _, err := d.ExecContext(ctx,
		`INSERT INTO users (id, email, password_hash, created_at, updated_at)
		 VALUES (?, 'who?', ?, ?, ?)`,
		id, "hash", "2026-09-06T00:00:00Z", "2026-09-06T00:00:00Z"); err != nil {
		t.Fatalf("insert with literal '?': %v", err)
	}

	var email string
	if err := d.QueryRowContext(ctx,
		`SELECT email FROM users WHERE id = ? AND password_hash = ?`, id, "hash").Scan(&email); err != nil {
		t.Fatalf("select: %v", err)
	}
	if email != "who?" {
		t.Errorf("literal '?' was not preserved: got %q", email)
	}
}

// TestRebindInTransaction covers the Tx wrapper. A transaction that did not
// rebind would fail on its first parameter, and because the non-transactional
// paths all work, that failure is easy to miss in review.
func TestRebindInTransaction(t *testing.T) {
	ctx := context.Background()
	d := newTestDB(t)

	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO users (id, email, password_hash, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?)`,
		"tx-user", "tx@example.com", "hash", "2026-09-06T00:00:00Z", "2026-09-06T00:00:00Z"); err != nil {
		_ = tx.Rollback()
		t.Fatalf("tx exec with ? placeholders: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	var email string
	if err := d.QueryRowContext(ctx, `SELECT email FROM users WHERE id = ?`, "tx-user").Scan(&email); err != nil {
		t.Fatalf("read back after commit: %v", err)
	}
	if email != "tx@example.com" {
		t.Errorf("got %q, want tx@example.com", email)
	}
}

// TestForeignKeyIsEnforced confirms the ALTER TABLE constraints are live, not
// merely declared. SQLite silently accepts orphan rows when foreign_keys is off;
// the schema's whole point is that PostgreSQL does not.
func TestForeignKeyIsEnforced(t *testing.T) {
	ctx := context.Background()
	d := newTestDB(t)

	_, err := d.ExecContext(ctx,
		`INSERT INTO session_progress (session_id, user_id, position_ms, completed_items, last_updated_at)
		 VALUES (?, ?, ?, ?, ?)`,
		"no-such-session", "no-such-user", 0, 0, "2026-09-06T00:00:00Z")
	if err == nil {
		t.Fatal("expected a foreign key violation, insert succeeded")
	}
	if !strings.Contains(err.Error(), "foreign key") {
		t.Errorf("expected a foreign key error, got: %v", err)
	}
}
