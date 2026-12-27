package rows

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"bindnet/backend/internal/platform/embedded/store"
)

func source(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	exec(t, db, `INSERT INTO snx_settings (id, host) VALUES (1, true)`)
	return db
}

func exec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func TestVerifyFindsDifferences(t *testing.T) {
	ctx := context.Background()
	for name, change := range map[string]string{
		"valor": `UPDATE snx_settings SET host = false`, "falta": `DELETE FROM snx_settings`,
		"a mais": `INSERT INTO snx_settings (id) VALUES (2)`,
	} {
		a, b := source(t), source(t)
		exec(t, b, `UPDATE snx_settings SET updated_at = $1`, "2026-01-01 00:00:00+00:00")
		exec(t, a, `UPDATE snx_settings SET updated_at = $1`, "2026-01-01 00:00:00+00:00")
		columns, err := Describe(ctx, a, "snx_settings")
		if err != nil {
			t.Fatal(err)
		}
		if err := Verify(ctx, a, b, "snx_settings", columns); err != nil {
			t.Fatal(err)
		}
		exec(t, b, change)
		if Verify(ctx, a, b, "snx_settings", columns) == nil {
			t.Fatalf("%s: a diferenca passou", name)
		}
	}
}
