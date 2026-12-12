package db

import (
	"fmt"
	"regexp"
	"strings"
)

// MigrationScript renders one migration as a self-contained SQL script that
// does exactly what Migrate does for it: take the migration advisory lock,
// create the ledger if needed, apply the SQL and record the version and
// checksum, all in one transaction.
//
// It exists for hosts where the migration job cannot open a PostgreSQL
// connection but SQL can still be run, such as a managed database's SQL
// editor or HTTPS query API (Supabase's, for one). A database built this way
// is indistinguishable from one built by `iconfess-server --migrate`: the
// ledger rows carry the same checksums, so a later --migrate or a verify-mode
// server accepts it and continues from where the scripts stopped.
//
// The script refuses, and so rolls back, if the version is already in the
// ledger. Scripts must be run in version order.
//
// ScriptOptions adjusts the session a migration script runs in. Both settings
// last for the script's transaction only (SET LOCAL).
type ScriptOptions struct {
	// Role, when set, is the role the migration runs as, so the objects are
	// owned by the app's role even when an administrator runs the script.
	Role string
	// SearchPath, when set, puts the schema outside public. The app's role
	// then needs the same search_path (ALTER ROLE ... SET search_path).
	SearchPath string
}

func MigrationScript(m Migration, opts ScriptOptions) (string, error) {
	if !versionPattern.MatchString(m.Version) {
		return "", fmt.Errorf("migration %s: version %q is not numeric", m.Filename, m.Version)
	}
	if !checksumPattern.MatchString(m.Checksum) {
		return "", fmt.Errorf("migration %s: bad checksum", m.Filename)
	}
	if strings.ContainsAny(m.Filename, "'\\") {
		return "", fmt.Errorf("migration %s: filename cannot be quoted safely", m.Filename)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "-- %s (checksum %s)\n", m.Filename, m.Checksum)
	b.WriteString("BEGIN;\n")
	if opts.Role != "" {
		if !identPattern.MatchString(opts.Role) {
			return "", fmt.Errorf("role %q: use a plain lower-case role name", opts.Role)
		}
		fmt.Fprintf(&b, "SET LOCAL ROLE %s;\n", opts.Role)
	}
	if opts.SearchPath != "" {
		if !searchPathPattern.MatchString(opts.SearchPath) {
			return "", fmt.Errorf("search path %q: use plain schema names separated by commas", opts.SearchPath)
		}
		fmt.Fprintf(&b, "SET LOCAL search_path TO %s;\n", opts.SearchPath)
	}
	fmt.Fprintf(&b, "SELECT pg_advisory_xact_lock(%d);\n", migrationLockKey)
	b.WriteString(ledgerDDL + ";\n")
	fmt.Fprintf(&b, "DO $iconfess_guard$ BEGIN\n"+
		"  IF EXISTS (SELECT 1 FROM %s WHERE version = '%s') THEN\n"+
		"    RAISE EXCEPTION 'migration %s is already applied';\n"+
		"  END IF;\n"+
		"END $iconfess_guard$;\n", ledgerTable, m.Version, m.Version)
	statements, err := splitSQLStatements(m.SQL)
	if err != nil {
		return "", fmt.Errorf("migration %s: %w", m.Filename, err)
	}
	for _, stmt := range statements {
		b.WriteString(stmt)
		b.WriteString(";\n")
	}
	fmt.Fprintf(&b, "INSERT INTO %s (version, filename, checksum) VALUES ('%s', '%s', '%s');\n",
		ledgerTable, m.Version, m.Filename, m.Checksum)
	b.WriteString("COMMIT;\n")
	return b.String(), nil
}

var (
	versionPattern    = regexp.MustCompile(`^[0-9]+$`)
	checksumPattern   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	identPattern      = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)
	searchPathPattern = regexp.MustCompile(`^[a-z_][a-z0-9_]*(, ?[a-z_][a-z0-9_]*)*$`)
)
