package db_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Teamthy/i-confess/internal/db"
	"github.com/Teamthy/i-confess/internal/db/dbtest"
)

// emptyDatabase creates a database with no schema at all and returns a
// connection string for it.
func emptyDatabase(t *testing.T, suffix string) string {
	t.Helper()
	adminURL := dbtest.URL(t)
	admin, err := sql.Open("postgres", adminURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	name := fmt.Sprintf("iconfess_script_%s_%d", suffix, os.Getpid())
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, _ = admin.ExecContext(ctx, "DROP DATABASE IF EXISTS "+name)
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer ccancel()
		_, _ = admin.ExecContext(cctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})
	fields := strings.Fields(adminURL)
	for i, f := range fields {
		if strings.HasPrefix(f, "dbname=") {
			fields[i] = "dbname=" + name
			return strings.Join(fields, " ")
		}
	}
	return adminURL + " dbname=" + name
}

// TestMigrationScriptsMatchMigrate builds a database only from the rendered
// scripts, in a non-public schema as a Supabase project would, and checks
// that the migration runner and verify mode both accept it as fully migrated.
func TestMigrationScriptsMatchMigrate(t *testing.T) {
	for _, tc := range []struct{ name, schema string }{{"public", ""}, {"schema", "iconfess"}} {
		t.Run(tc.name, func(t *testing.T) {
			url := emptyDatabase(t, tc.name)
			conn, err := sql.Open("postgres", url)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			conn.SetMaxOpenConns(1)
			var opts db.ScriptOptions
			if tc.schema != "" {
				// The Supabase layout: a dedicated owner role and schema,
				// with the scripts run by an administrator as that role.
				role := fmt.Sprintf("iconfess_script_owner_%d", os.Getpid())
				for _, q := range []string{
					"CREATE ROLE " + role + " NOLOGIN",
					"GRANT " + role + " TO CURRENT_USER WITH SET TRUE, INHERIT FALSE",
					"CREATE SCHEMA " + tc.schema + " AUTHORIZATION " + role,
				} {
					if _, err := conn.Exec(q); err != nil {
						t.Fatalf("%s: %v", q, err)
					}
				}
				t.Cleanup(func() {
					_, _ = conn.Exec("DROP SCHEMA " + tc.schema + " CASCADE")
					_, _ = conn.Exec("DROP ROLE " + role)
				})
				opts = db.ScriptOptions{Role: role, SearchPath: tc.schema}
			}
			ms, err := db.Migrations()
			if err != nil {
				t.Fatal(err)
			}
			for _, m := range ms {
				script, err := db.MigrationScript(m, opts)
				if err != nil {
					t.Fatal(err)
				}
				// No arguments: lib/pq sends this as one simple-protocol
				// query, the way a SQL editor or HTTPS query API does.
				if _, err := conn.Exec(script); err != nil {
					t.Fatalf("%s: %v", m.Filename, err)
				}
			}

			// Running a script twice is refused and changes nothing.
			again, _ := db.MigrationScript(ms[len(ms)-1], opts)
			if _, err := conn.Exec(again); err == nil || !strings.Contains(err.Error(), "already applied") {
				t.Fatalf("re-running %s: got %v, want an already-applied refusal", ms[len(ms)-1].Filename, err)
			}
			if _, err := conn.Exec("ROLLBACK"); err != nil {
				t.Fatal(err)
			}

			// Nothing leaked into public when a schema was chosen.
			if tc.schema != "" {
				var n int
				if err := conn.QueryRow(`SELECT count(*) FROM pg_tables WHERE schemaname = 'public'`).Scan(&n); err != nil {
					t.Fatal(err)
				}
				if n != 0 {
					t.Fatalf("%d tables were created in public", n)
				}
				var other int
				if err := conn.QueryRow(`SELECT count(*) FROM pg_tables WHERE schemaname = $1 AND tableowner <> $2`,
					tc.schema, opts.Role).Scan(&other); err != nil {
					t.Fatal(err)
				}
				if other != 0 {
					t.Fatalf("%d tables are not owned by %s", other, opts.Role)
				}
			}

			// The real runner sees nothing to do and verify mode accepts it.
			runURL := url
			if tc.schema != "" {
				runURL += " search_path=" + tc.schema
			}
			run, err := sql.Open("postgres", runURL)
			if err != nil {
				t.Fatal(err)
			}
			defer run.Close()
			if err := db.Migrate(run); err != nil {
				t.Fatalf("Migrate after scripts: %v", err)
			}
			if err := db.VerifyMigrations(run); err != nil {
				t.Fatalf("VerifyMigrations after scripts: %v", err)
			}
			var applied int
			if err := run.QueryRow(`SELECT count(*) FROM schema_migrations`).Scan(&applied); err != nil {
				t.Fatal(err)
			}
			if applied != len(ms) {
				t.Fatalf("ledger has %d rows, want %d", applied, len(ms))
			}
		})
	}
}

func TestMigrationScriptRejectsUnsafeSearchPath(t *testing.T) {
	ms, err := db.Migrations()
	if err != nil {
		t.Fatal(err)
	}
	for _, sp := range []string{"x; DROP TABLE users", "Public", "a,,b", "\"q\""} {
		if _, err := db.MigrationScript(ms[0], db.ScriptOptions{SearchPath: sp}); err == nil {
			t.Errorf("search path %q accepted", sp)
		}
		if _, err := db.MigrationScript(ms[0], db.ScriptOptions{Role: sp}); err == nil {
			t.Errorf("role %q accepted", sp)
		}
	}
}
