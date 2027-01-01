package meshtunnel

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"bindnet/backend/internal/meshtunnel/sites"
	"bindnet/backend/internal/meshtunnel/tunnels"
	"bindnet/backend/internal/meshtunnel/zones"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/actions"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/store"
	"bindnet/backend/internal/platform/domain"
)

// O nome local so existe enquanto o dono deste computador o quiser, e nunca por cima de um site daqui.
func TestLocalNamesFollowTheOwnersChoice(t *testing.T) {
	before := domain.Base()
	t.Cleanup(func() { domain.Set(before) })
	// O nome e sempre o de local.com, tambem num computador com outro dominio base.
	for _, base := range []string{"local.com", "00.bnet.com"} {
		domain.Set(base)
		t.Run(base, localNamesFollowTheOwnersChoice)
	}
}

func localNamesFollowTheOwnersChoice(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	const id = "44444444-4444-4444-8444-444444444444"
	t.Cleanup(func() { db.Exec(`DELETE FROM mesh_pairings; DELETE FROM local_dns_records`); db.Close() })
	if _, err := db.Exec(`DELETE FROM mesh_pairings`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO mesh_pairings (id, role, state, peer_name, peer_fingerprint, shared_key, peer_ca) VALUES ($1::uuid, 'issuer', 'active', 'B', $2, 'chave', 'CA')`, id, strings.Repeat("b", 32)); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, nil, nil)
	s.root = t.TempDir()
	s.pairings = pairing.NewService(db, "", nil)
	if err := sites.Write(s.root, "flow", "server {\n    listen 80;\n    server_name flow.local.com;\n}\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM local_dns_records; INSERT INTO local_dns_records (hostname, loopback_offset, source) VALUES ('nota.local.com', 900, 'manual'), ('loja.local.com', 901, 'dynamic')`); err != nil {
		t.Fatal(err)
	}
	a := &actions.Actions{Node: node.New(db, "", nil)}
	names := func() (found []string) {
		all, err := s.withLocalNames(context.Background(), []tunnels.Tunnel{{Domain: "b.bnet.com", Pairing: id, Names: []string{"loja.b.bnet.com", "flow.b.bnet.com", "nota.b.bnet.com", "outro.b.bnet.com", "admin.bindnet.b.bnet.com", "nginx.b.bnet.com"}}}, zones.New([]string{"meu.bnet.com"}, nil))
		if err != nil {
			t.Fatal(err)
		}
		for _, one := range all[1:] {
			found = append(found, one.Domain)
		}
		return found
	}
	if got := names(); len(got) != 0 {
		t.Fatalf("sem pedir: %v", got)
	}
	if p, err := a.UseLocalNames(context.Background(), id, []string{"Loja.b.bnet.com", "flow.b.bnet.com", "nota.b.bnet.com"}, nil); err != nil || len(p.LocalNames) != 3 {
		t.Fatal(p.LocalNames, err)
	}
	if got := names(); len(got) != 1 || got[0] != "loja.local.com" {
		t.Fatalf("ligado: %v", got)
	}
	// Quem da tudo: os nomes nascem sozinhos, ate o dono deste computador os desligar.
	if _, err := db.Exec(`UPDATE mesh_pairings SET peer_offer_enabled = true, peer_offer_services = '{loja.b.bnet.com,flow.b.bnet.com,nota.b.bnet.com,outro.b.bnet.com,admin.bindnet.b.bnet.com,nginx.b.bnet.com}'`); err != nil {
		t.Fatal(err)
	}
	off := false
	for _, step := range []struct {
		local bool
		auto  *bool
		want  int
	}{{false, nil, 0}, {true, nil, 2}, {true, &off, 0}} {
		if _, err := store.SetPeerOfferLocal(context.Background(), db, id, step.local); err != nil {
			t.Fatal(err)
		}
		if _, err := a.UseLocalNames(context.Background(), id, nil, step.auto); err != nil {
			t.Fatal(err)
		}
		if got := names(); len(got) != step.want {
			t.Fatalf("%+v: %v", step, got)
		}
	}
	if _, err := a.UseLocalNames(context.Background(), id, []string{"loja.b.bnet.com"}, nil); err != nil || len(names()) != 1 {
		t.Fatal(names(), err)
	}
	if _, err := db.Exec(`UPDATE mesh_pairings SET state = 'revoked_remote'`); err != nil {
		t.Fatal(err)
	}
	if got := names(); len(got) != 0 {
		t.Fatalf("depois de revogado: %v", got)
	}
}
