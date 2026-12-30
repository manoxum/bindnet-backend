package blocklists

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/hotspot/store/contentstore"
)

// So numa base descartavel com as migracoes: muda as categorias, os planos e o filtro.
func TestOnlyUsedListsAreDownloaded(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var hits, mode atomic.Int32 // mode: 0 lista, 1 erro, 2 vazia
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		switch mode.Load() {
		case 1:
			w.WriteHeader(http.StatusBadGateway)
		case 0:
			_, _ = w.Write([]byte("0.0.0.0 um.test\n0.0.0.0 dois.test\n"))
		}
	}))
	defer server.Close()
	run := func(query string, args ...any) {
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	find := func(slug string) contentstore.ContentCategory {
		list, err := contentstore.ListContentCategories(db)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range list {
			if c.Slug == slug {
				return c
			}
		}
		t.Fatal("categoria em falta: " + slug)
		return contentstore.ContentCategory{}
	}
	run(`UPDATE hotspot_content_categories SET source_urls = $1 WHERE source_urls <> ''`, server.URL)
	run(`UPDATE dns_global_filter SET enabled = false`)
	run(`DELETE FROM hotspot_content_rules`)

	// Ninguem usa nada (o filtro desligado nao conta): nao se descarrega.
	run(`INSERT INTO dns_global_filter (id, enabled, block_categories) VALUES (1, false, 'ads')
		ON CONFLICT (id) DO UPDATE SET enabled = false, block_categories = 'ads'`)
	syncDue(db)
	if c := find("ads"); hits.Load() != 0 || c.Used || c.Ready {
		t.Fatalf("sem uso: %d descargas, %+v", hits.Load(), c)
	}
	// Ligar o filtro: ate chegar, esta em uso e nao protege; o aviso traz logo.
	run(`UPDATE dns_global_filter SET enabled = true`)
	if c := find("ads"); !c.Used || c.Ready || c.DomainCount != 0 {
		t.Fatalf("por chegar: %+v", c)
	}
	go StartSyncLoop(db)
	Wake()
	for start := time.Now(); !find("ads").Ready; time.Sleep(20 * time.Millisecond) {
		if time.Since(start) > 5*time.Second {
			t.Fatal("a lista nao veio logo")
		}
	}
	if c := find("ads"); c.DomainCount != 2 || hits.Load() != 1 {
		t.Fatalf("chegou: %d descargas, %+v", hits.Load(), c)
	}
	// Uma regra de um plano com a descarga a falhar: fica por chegar, com a razao.
	mode.Store(1)
	run(`INSERT INTO hotspot_content_plans (name) VALUES ('ensaio') ON CONFLICT (name) DO NOTHING`)
	run(`INSERT INTO hotspot_content_rules (plan_id, kind, value) SELECT id, 'category', 'adult' FROM hotspot_content_plans WHERE name = 'ensaio'`)
	syncDue(db)
	if c := find("adult"); !c.Used || c.Ready || lastFailure("adult") == "" {
		t.Fatalf("falhada: %+v %q", c, lastFailure("adult"))
	}
	tried := hits.Load()
	syncDue(db)
	if hits.Load() != tried {
		t.Fatal("repetiu antes do tempo")
	}
	// Vazia nao conta como chegada; a seguir, com o aviso, vem.
	mode.Store(2)
	failures.Delete("adult")
	syncDue(db)
	if find("adult").Ready || lastFailure("adult") != "a lista veio vazia" {
		t.Fatalf("vazia: %q", lastFailure("adult"))
	}
	mode.Store(0)
	Wake()
	for start := time.Now(); !find("adult").Ready; time.Sleep(20 * time.Millisecond) {
		if time.Since(start) > 5*time.Second {
			t.Fatal("nao voltou a tentar")
		}
	}
	// Uma resposta vazia numa lista que ja ha mantem-na, e deixar de usar tambem.
	mode.Store(2)
	if err := syncContentCategory(db, find("adult")); err == nil || !find("adult").Ready {
		t.Fatal("a lista vazia apagou a que havia")
	}
	run(`UPDATE dns_global_filter SET enabled = false`)
	if c := find("ads"); c.Used || !c.Ready || c.DomainCount != 2 {
		t.Fatalf("sem uso guarda os dominios: %+v", c)
	}
}
