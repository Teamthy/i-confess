package db

import (
	"strings"
	"testing"
)

func TestCheckNotTransactionPooler(t *testing.T) {
	for dsn, wantErr := range map[string]bool{
		"postgres://postgres.ref:pw@aws-0-eu-central-1.pooler.supabase.com:6543/postgres":   true,
		"postgresql://postgres.ref:pw@aws-0-eu-central-1.pooler.supabase.com:5432/postgres": false,
		"postgres://postgres:pw@db.ref.supabase.co:5432/postgres?sslmode=require":           false,
		"host=pooler.supabase.com port=6543 user=u password=pw dbname=postgres":             true,
		"host=127.0.0.1 port=5432 user=u password=pw dbname=postgres":                       false,
		"host=127.0.0.1 user=u dbname=postgres":                                             false,
	} {
		err := CheckNotTransactionPooler(dsn)
		if (err != nil) != wantErr {
			t.Errorf("%q: err = %v, want error %v", dsn, err, wantErr)
		}
		if err != nil && strings.Contains(err.Error(), "pw") {
			t.Errorf("error leaks the DSN: %v", err)
		}
	}
}
