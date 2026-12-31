package contentstore

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// So numa base descartavel com as migracoes.
func TestDomainFilesAndBack(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close(); lists.Store(nil) })
	dir := filepath.Join(t.TempDir(), "lists")
	run := func(query string) {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	category := func() ContentCategory {
		list, err := ListContentCategories(db)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range list {
			if c.Slug == "social" {
				return c
			}
		}
		t.Fatal("categoria em falta")
		return ContentCategory{}
	}
	run(`DELETE FROM hotspot_content_category_domains WHERE category_slug = 'social'`)
	run(`UPDATE hotspot_content_categories SET source_urls = 'http://exemplo.test' WHERE slug = 'social'`)
	if err := UseDomainFiles(db, dir, true); err != nil {
		t.Fatal(err)
	}
	if category().Ready {
		t.Fatal("sem ficheiro nao esta pronta")
	}
	count, err := ReplaceCategoryDomains(db, "social", func(add func(string) error) error { return add("a.test") })
	if c := category(); err != nil || count != 1 || !c.Ready || c.DomainCount != 1 || c.LastSyncedAt == nil {
		t.Fatalf("%d %v %+v", count, err, c)
	}
	var rows int
	_ = db.QueryRow(`SELECT count(*) FROM hotspot_content_category_domains WHERE category_slug = 'social'`).Scan(&rows)
	if rows != 0 {
		t.Fatal("a lista em ficheiro nao se grava na base")
	}
	// Desativada mas usada por um plano: sem lista descarrega-se na mesma, com
	// lista deixa de se atualizar.
	run(`INSERT INTO hotspot_content_plans (name) VALUES ('ensaio-ficheiros') ON CONFLICT (name) DO NOTHING`)
	run(`INSERT INTO hotspot_content_rules (plan_id, kind, value) SELECT id, 'category', 'social'
		FROM hotspot_content_plans WHERE name = 'ensaio-ficheiros' ON CONFLICT DO NOTHING`)
	run(`UPDATE hotspot_content_categories SET enabled = false WHERE slug = 'social'`)
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM hotspot_content_plans WHERE name = 'ensaio-ficheiros'`)
		_, _ = db.Exec(`UPDATE hotspot_content_categories SET enabled = true WHERE slug = 'social'`)
	})
	toSync := func() bool {
		list, err := ContentCategoriesToSync(db)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range list {
			if c.Slug == "social" {
				return true
			}
		}
		return false
	}
	if toSync() {
		t.Fatal("desativada e com lista nao se atualiza")
	}
	if err := os.Rename(filepath.Join(dir, "social.bnbl"), filepath.Join(dir, "guardada")); err != nil {
		t.Fatal(err)
	}
	if !toSync() {
		t.Fatal("desativada, usada por um plano e sem lista tem de se descarregar")
	}
	if err := os.Rename(filepath.Join(dir, "guardada"), filepath.Join(dir, "social.bnbl")); err != nil {
		t.Fatal(err)
	}
	// Um ficheiro danificado deixa de estar pronto: volta a descarregar-se.
	file := filepath.Join(dir, "social.bnbl")
	data, err := os.ReadFile(file)
	if err != nil || os.WriteFile(file, data[:len(data)-1], 0o644) != nil {
		t.Fatal(err)
	}
	if c := category(); c.Ready || c.DomainCount != 0 {
		t.Fatalf("danificado nao esta pronto: %+v", c)
	}
	// Voltar atras: o ficheiro fica ate a lista estar gravada na base.
	left := func() bool { _, err := os.Stat(file); return err == nil }
	if err := UseDomainFiles(db, dir, false); err != nil {
		t.Fatal(err)
	}
	if c := category(); !left() || c.LastSyncedAt != nil {
		t.Fatalf("no arranque nao se apaga nada: %v %+v", left(), c)
	}
	_, err = ReplaceCategoryDomains(db, "social", func(func(string) error) error { return errors.New("sem internet") })
	if err == nil || !left() {
		t.Fatal("uma descarga falhada nao pode apagar o ficheiro")
	}
	_, err = ReplaceCategoryDomains(db, "social", func(add func(string) error) error { return add("a.test") })
	if c := category(); err != nil || left() || !c.Ready {
		t.Fatalf("gravada na base, o ficheiro sai: %v %v %+v", err, left(), c)
	}
}
