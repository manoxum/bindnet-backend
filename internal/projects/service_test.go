package projects

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/cert"
	"bindnet/backend/internal/cert/nginxfiles"
)

// Corre so com uma base descartavel com as migracoes aplicadas.
func setup(t *testing.T) (*Service, *fakeEdge, *time.Time) {
	url := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if url == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A não definido")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	_, _ = db.Exec(`DELETE FROM dev_projects`)
	nginxfiles.BackendConfigPath = t.TempDir()
	ca, err := cert.LoadOrImportCA(db)
	if err != nil {
		t.Fatal(err)
	}
	edge := &fakeEdge{files: map[string]string{"outra": "server_name ocupada.local.com;"}, enabled: map[string]bool{"outra": true}}
	s := NewService(Options{DB: db, Edge: edge, Certs: cert.NewSiteCertificates(db, ca),
		Zone: func(context.Context) (string, error) { return "local.com", nil }})
	now := time.Now()
	s.bridge, s.now = "127.0.0.1", func() time.Time { return now }
	return s, edge, &now
}

func TestProjectLifecycle(t *testing.T) {
	s, edge, now := setup(t)
	ctx, key, secret := context.Background(), strings.Repeat("0a", 16), strings.Repeat("ab", 24)
	report := Report{Beacon: Beacon{Port: beacon(t, secret), Secret: secret},
		Running: []Running{{Key: key, Name: "ocupada", Kind: "Vite", Port: 5173}}}
	request := Request{Key: key, Port: 5173, Name: "loja"}
	if _, err := s.Publish(ctx, request); !errors.Is(err, ErrInvalid) {
		t.Fatalf("um projeto que ninguem viu nao se publica: %v", err)
	}
	if _, err := s.Computer(ctx, Report{Beacon: Beacon{Port: beacon(t, "nada"), Secret: secret}}); !errors.Is(err, ErrElsewhere) {
		t.Fatalf("outro computador devia ser recusado: %v", err)
	}
	view, err := s.Computer(ctx, report)
	if err != nil || len(view.Running) != 1 || view.Running[0].Suggested != "ocupada-dev" {
		t.Fatalf("lista: %+v %v", view, err)
	}
	for _, name := range []string{"ocupada", "admin", "a.b", "x;y"} {
		if _, err := s.Publish(ctx, Request{Key: key, Port: 5173, Name: name}); err == nil {
			t.Fatalf("%q devia ser recusado", name)
		}
	}
	p, err := s.Publish(ctx, request)
	if err != nil || p.State != StateOpening || edge.saves != 0 {
		t.Fatalf("publicar so reserva o nome: %+v %v", p, err)
	}
	if _, err := s.Publish(ctx, request); !errors.Is(err, ErrConflict) {
		t.Fatalf("repetir devia dar conflito: %v", err)
	}

	edge.refuse = true
	report.Relays = []Relay{{ID: p.ID, Port: 5173, RelayPort: 41234}, {ID: p.ID, Port: 5432, RelayPort: 41235}}
	view, _ = s.Computer(ctx, report)
	_, _ = s.Computer(ctx, report)
	if view.Published[0].State != StateFailed || edge.saves != 1 {
		t.Fatalf("recusado pelo nginx espera antes de repetir: %+v %d", view.Published, edge.saves)
	}
	edge.refuse, *now = false, now.Add(retryAfter)
	view, _ = s.Computer(ctx, report)
	_, _ = s.Computer(ctx, report)
	content := edge.files["bindnet-project-loja"]
	if view.Published[0].State != StateActive || edge.saves != 2 || !strings.Contains(content, "http://127.0.0.1:41234;") || len(view.Running) != 0 {
		t.Fatalf("devia estar a atender uma vez so: %+v %d", view, edge.saves)
	}
	if _, err := s.DB.Exec(`INSERT INTO local_dns_records (hostname, loopback_offset, source) VALUES ('loja.local.com', 999, 'dynamic')`); err != nil {
		t.Fatal(err)
	}

	*now = now.Add(goneAfter - time.Second)
	s.sweep(ctx)
	if view, _ = s.View(ctx); len(view.Published) != 1 || view.Published[0].State != StateStopped {
		t.Fatalf("parado ha pouco tempo fica: %+v", view.Published)
	}
	if _, err := s.Pin(ctx, p.ID, true); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(time.Hour)
	if s.sweep(ctx); len(edge.files) != 2 {
		t.Fatal("uma publicacao fixa nao sai sozinha")
	}
	_, _ = s.Pin(ctx, p.ID, false)
	s.sweep(ctx)
	var left int
	_ = s.DB.QueryRow(`SELECT (SELECT count(*) FROM dev_projects) + (SELECT count(*) FROM certificates WHERE name = 'bindnet-project-loja')
		+ (SELECT count(*) FROM local_dns_records WHERE hostname = 'loja.local.com')`).Scan(&left)
	if _, err := os.Stat(nginxfiles.BackendConfigPath + "/ssl/bindnet-project-loja"); left != 0 || len(edge.files) != 1 || !os.IsNotExist(err) {
		t.Fatalf("ficaram restos: %d linhas, %v, %v", left, edge.files, err)
	}
	if _, err := s.Stop(ctx, p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("parar duas vezes: %v", err)
	}
}
