package db

import (
	"errors"
	"net/url"
	"strings"
)

// supabaseTransactionPort is the port of Supabase's shared transaction-mode
// pooler (Supavisor). Its session-mode pooler and direct connections use 5432.
const supabaseTransactionPort = "6543"

// ErrTransactionPooler is returned for a connection string that points at a
// transaction-mode pooler. The migration runner holds a session advisory lock
// and lib/pq's extended-protocol queries span more than one round trip, and
// neither survives the pooler handing the next statement to another backend.
var ErrTransactionPooler = errors.New("connection string uses port 6543, Supabase's transaction-mode pooler; " +
	"use the session pooler or the direct connection (port 5432) instead - see docs/SUPABASE.md")

// CheckNotTransactionPooler rejects a DSN that targets port 6543. It reads both
// URL (postgres://...:6543/db) and keyword (port=6543) forms and never returns
// the DSN in its error, since the DSN carries the password.
func CheckNotTransactionPooler(dsn string) error {
	if dsnPort(dsn) == supabaseTransactionPort {
		return ErrTransactionPooler
	}
	return nil
}

func dsnPort(dsn string) string {
	dsn = strings.TrimSpace(dsn)
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			return ""
		}
		return u.Port()
	}
	for _, f := range strings.Fields(dsn) {
		if v, ok := strings.CutPrefix(f, "port="); ok {
			return strings.Trim(v, `'`)
		}
	}
	return ""
}
