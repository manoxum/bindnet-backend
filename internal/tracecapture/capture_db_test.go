package tracecapture

import (
	"context"
	"database/sql"
	"net/http"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/trace"
)

// So numa base descartavel com as migracoes: o rasto nao se apaga.
func TestWatchAndEnrichAgainstRealTables(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	mac := "02:00:00:00:00:01"
	for _, query := range []string{
		`INSERT INTO hotspot_device_sessions (mac_address, ended_at, total_bytes) VALUES ('` + mac + `', CURRENT_TIMESTAMP, 42)`,
		`INSERT INTO backup_results (finished_at, error, size_bytes) VALUES (CURRENT_TIMESTAMP, '', 7)`,
	} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	c := New(trace.New(db), nil)
	var found []trace.Event
	add := func(e trace.Event) { found = append(found, e) }
	since := time.Now().Add(-time.Minute)
	if err := sessions(ctx, db, since, add); err != nil {
		t.Fatal(err)
	}
	if err := copies(ctx, db, since, add); err != nil {
		t.Fatal(err)
	}
	if len(found) != 3 || found[1].Action != "disconnected" || found[1].Moved != 42 || found[2].Channel != "backup" {
		t.Fatalf("%+v", found)
	}
	for _, e := range append(found, found...) {
		e.Source = "backend"
		c.write(ctx, e)
	}
	lines, err := trace.New(db).List(ctx, trace.Filter{Limit: 50})
	if err != nil || len(lines) != 3 {
		t.Fatalf("%v: %d linhas", err, len(lines))
	}
	event := trace.Event{PairingID: "11111111-2222-3333-4444-555555555555"}
	if _, err := db.Exec(`INSERT INTO mesh_pairings (id, peer_name) VALUES ($1, 'Portatil')`, event.PairingID); err != nil {
		t.Fatal(err)
	}
	NewDirectory(db, nil).Enrich(ctx, &event)
	if event.DeviceName != "Portatil" {
		t.Fatalf("nome: %+v", event)
	}
}

func TestAuditKeepsNoVoucherCode(t *testing.T) {
	c := New(nil, nil)
	c.Audit(context.Background(), "voucher_redeemed", "aa:bb:cc:dd:ee:ff", map[string]any{"code": "VALE123"})
	e := drain(c)[0]
	if _, kept := e.Details["code"]; kept || e.MAC == "" || e.Direction != trace.In {
		t.Fatalf("%+v", e)
	}
}

// A referencia posta durante o pedido chega a linha, pela rota ou pela auditoria.
func TestCopyReferenceReachesTheTrace(t *testing.T) {
	c := New(nil, nil)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/files", func(_ http.ResponseWriter, r *http.Request) { trace.SetRef(r.Context(), "r1") })
	mux.HandleFunc("POST /api/named", func(_ http.ResponseWriter, r *http.Request) {
		trace.SetRef(r.Context(), "r2")
		c.Audit(context.WithoutCancel(r.Context()), "file_uploaded", "ana", nil)
	})
	h := c.Wrap(mux, func(*http.Request) string { return "ana" }, mux)
	call(h, "POST", "/api/files", "abc")
	call(h, "POST", "/api/named", "")
	found := drain(c)
	if len(found) != 2 || found[0].BackupRef != "r1" || found[1].BackupRef != "r2" {
		t.Fatalf("%+v", found)
	}
}
