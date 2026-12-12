// Command migrate-sql writes each embedded migration as a standalone SQL
// script (see db.MigrationScript), for databases the migration job cannot
// reach directly but where SQL can be run: a managed database's SQL editor or
// HTTPS query API. Prefer `iconfess-server --migrate` whenever a direct or
// session-pooled connection is possible.
//
//	go run ./cmd/migrate-sql -out /tmp/migrations                 # all
//	go run ./cmd/migrate-sql -out /tmp/migrations -after 0040     # pending only
//	go run ./cmd/migrate-sql -out /tmp/migrations -role iconfess_app -search-path iconfess
//
// Run the files in name order. Each one is a transaction that refuses to run
// twice, so a failed or repeated file changes nothing.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Teamthy/i-confess/internal/db"
)

func main() {
	out := flag.String("out", "", "directory to write NNNN_name.sql scripts into (required)")
	after := flag.String("after", "", "only write migrations with a version greater than this")
	searchPath := flag.String("search-path", "", "schema(s) to SET LOCAL search_path to, for a schema other than public")
	role := flag.String("role", "", "role to SET LOCAL ROLE to, so the app role owns what an admin's script creates")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "migrate-sql: -out is required")
		os.Exit(2)
	}
	if err := run(*out, *after, db.ScriptOptions{Role: *role, SearchPath: *searchPath}); err != nil {
		fmt.Fprintln(os.Stderr, "migrate-sql:", err)
		os.Exit(1)
	}
}

func run(out, after string, opts db.ScriptOptions) error {
	ms, err := db.Migrations()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	n := 0
	for _, m := range ms {
		if after != "" && m.Version <= after {
			continue
		}
		script, err := db.MigrationScript(m, opts)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(out, m.Filename), []byte(script), 0o644); err != nil {
			return err
		}
		n++
	}
	fmt.Printf("wrote %d migration script(s) to %s\n", n, out)
	return nil
}
