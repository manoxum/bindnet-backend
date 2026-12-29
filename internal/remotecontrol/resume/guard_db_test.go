package resume

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const node = "11111111-2222-4333-8444-555555555555"

func TestGuard(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	for _, statement := range []string{
		`DELETE FROM mesh_pairings`, `DELETE FROM panel_config WHERE key = 'session_resume'`,
		`INSERT INTO mesh_pairings (id, role, state, peer_fingerprint, peer_name) VALUES ('` + node + `', 'issuer', 'active', 'cccccccccccccccc', 'outro')`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	g := New(db, func() {})
	wires, err := g.Wires(ctx)
	if wire, _ := wires(node); err != nil || wire != nil || !g.Open(ctx, node) {
		t.Fatal("desligada, a regra não tranca nem se diz ao agente", wire, err)
	}
	if _, err := db.Exec(`INSERT INTO panel_config (key, value, updated_at) VALUES ('session_resume', 'on', CURRENT_TIMESTAMP)`); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(`DELETE FROM panel_config WHERE key = 'session_resume'`)
	if g.Open(ctx, node) {
		t.Fatal("sem autorização fica trancado")
	}
	g.Authorize(node)
	if !g.Open(ctx, node) {
		t.Fatal("autorizado, abre")
	}
	if err := save(ctx, db, node, Policy{ResumeMinutes: 15, ReaskHours: 1}); err != nil {
		t.Fatal(err)
	}
	wires, _ = g.Wires(ctx)
	if wire, err := wires(node); err != nil || wire.ResumeMinutes != 15 || wire.ReaskHours != 1 || wire.AuthorizedAt == 0 || wire.Epoch == "" {
		t.Fatal("o agente recebe a escolha e o carimbo", wire, err)
	}
	g.Lock(node)
	if g.Open(ctx, node) {
		t.Fatal("bloqueado")
	}
}
