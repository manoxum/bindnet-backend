package embedded

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"bindnet/backend/internal/platform/embedded/store"
)

func openTest(t *testing.T) *sql.DB {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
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

const mac = "02:00:00:00:00:01"

// O papel do PostgreSQL e feito por outra base com as mesmas tabelas; contra o
// verdadeiro corre TestPostgresRoundTrip.
func source(t *testing.T) *sql.DB {
	db := openTest(t)
	exec(t, db, `INSERT INTO snx_settings (id, host) VALUES (1, true)`)
	exec(t, db, `INSERT INTO snx_access (mac) VALUES ($1)`, mac)
	return db
}

func open(t *testing.T, postgres *sql.DB, path, mode string) *Areas {
	t.Helper()
	areas, err := OpenAreas(context.Background(), postgres, path, mode)
	if err != nil {
		t.Fatal(err)
	}
	return areas
}

func TestImportOnceAndReturn(t *testing.T) {
	postgres, path := source(t), filepath.Join(t.TempDir(), "x.db")
	if open(t, postgres, path, ModeOff).For("snx") != postgres {
		t.Fatal("desligada, a area vive no PostgreSQL")
	}
	areas := open(t, postgres, path, ModeOn)
	db := areas.For("snx")
	if db == postgres || count(t, db, "snx_access") != 1 || !areas.Holds("snx_access") || areas.Holds("ca") {
		t.Fatal("a area devia ter sido importada")
	}
	exec(t, db, `INSERT INTO snx_access (mac) VALUES ('02:00:00:00:00:02')`)
	_ = areas.Close()
	areas = open(t, postgres, path, ModeOn) // nao volta a importar por cima
	if count(t, areas.For("snx"), "snx_access") != 2 || count(t, postgres, "snx_access") != 1 {
		t.Fatal("o segundo arranque nao pode importar, nem mexer no PostgreSQL")
	}
	_ = areas.Close()
	if _, err := OpenAreas(context.Background(), postgres, path, ModeOff); err == nil || !strings.Contains(err.Error(), "return") {
		t.Fatalf("desligar sem devolver tem de ser recusado: %v", err)
	}
	if open(t, postgres, path, ModeReturn).For("snx") != postgres || count(t, postgres, "snx_access") != 2 {
		t.Fatal("a devolucao tem de levar as alteracoes")
	}
	open(t, postgres, path, ModeOff)
	if _, err := OpenAreas(context.Background(), postgres, path, "sim"); err == nil {
		t.Fatal("modo desconhecido")
	}
}

func TestFailedImportChangesNothing(t *testing.T) {
	postgres := source(t)
	exec(t, postgres, `ALTER TABLE snx_access ADD COLUMN extra TEXT`)
	path := filepath.Join(t.TempDir(), "x.db")
	if _, err := OpenAreas(context.Background(), postgres, path, ModeOn); err == nil || !strings.Contains(err.Error(), "extra") {
		t.Fatalf("uma coluna desconhecida tem de parar a importacao: %v", err)
	}
	db, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if count(t, db, "snx_settings") != 0 || count(t, db, "embedded_areas") != 0 {
		t.Fatal("a importacao falhada deixou restos")
	}
}
