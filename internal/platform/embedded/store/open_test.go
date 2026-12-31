package store

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func openTest(t *testing.T) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "x.db")
	db, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db, path
}

func exec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func count(t *testing.T, db *sql.DB, table string) (n int) {
	t.Helper()
	if err := db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestOpenIsPrivateAndRepeatable(t *testing.T) {
	db, path := openTest(t)
	exec(t, db, `INSERT INTO snx_access (mac) VALUES ('02:00:00:00:00:01')`)
	for _, name := range []string{path, path + "-wal"} {
		info, err := os.Stat(name)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %v %v", name, info.Mode(), err)
		}
	}
	again, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if count(t, again, "snx_access") != 1 {
		t.Fatal("reabrir perdeu dados")
	}
}

func TestDamagedFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	if err := os.WriteFile(path, []byte("isto nao e uma base de dados, e tem mais de cem bytes para o motor nao a tomar por vazia ....................."), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(context.Background(), path); err == nil {
		t.Fatal("um ficheiro estragado tem de ser recusado")
	}
}

func TestNewerSchemaIsRefused(t *testing.T) {
	db, path := openTest(t)
	exec(t, db, `INSERT INTO schema_versions (name, applied_at) VALUES ('schema/9999_futuro.sql', now())`)
	if again, err := Open(context.Background(), path); err == nil {
		again.Close()
		t.Fatal("um esquema mais novo tem de ser recusado")
	}
}

// Datas de fusos diferentes tem de se comparar pelo instante.
func TestTimesCompareAcrossZones(t *testing.T) {
	db, _ := openTest(t)
	now := time.Now()
	east := now.In(time.FixedZone("leste", 5*3600))
	exec(t, db, `INSERT INTO snx_access (mac, created_at) VALUES ('a', $1), ('b', now())`, east)
	var before int
	if err := db.QueryRow(`SELECT count(*) FROM snx_access WHERE created_at < $1`, now.Add(time.Minute)).Scan(&before); err != nil || before != 2 {
		t.Fatalf("anteriores = %d, %v", before, err)
	}
	var at time.Time
	if err := db.QueryRow(`SELECT created_at FROM snx_access WHERE mac = 'a'`).Scan(&at); err != nil || !at.Equal(now) {
		t.Fatalf("%v != %v (%v)", at, now, err)
	}
}

// Consultar enquanto se percorrem linhas nao pode bloquear.
func TestQueryInsideRows(t *testing.T) {
	db, _ := openTest(t)
	exec(t, db, `INSERT INTO snx_access (mac) VALUES ('a'), ('b')`)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, `SELECT mac FROM snx_access`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		if _, err := db.ExecContext(ctx, `INSERT INTO snx_settings (id, host) VALUES (1, true) ON CONFLICT (id) DO UPDATE SET host = EXCLUDED.host`); err != nil {
			t.Fatal(err)
		}
	}
}
