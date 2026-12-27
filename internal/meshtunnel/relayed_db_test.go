package meshtunnel

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	"bindnet/backend/internal/meshtunnel/tunnels"
	"bindnet/backend/internal/meshtunnel/zones"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// O que um par repassa ganha tunel sem rota de descoberta, com a CA e o token do
// par e o dono a quem ele o deve entregar; sem CA do par nao ganha nenhum.
func TestRelayedServicesGetATunnelThroughThePeer(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	peer, owner := strings.Repeat("b", 32), strings.Repeat("c", 32)
	const id = "33333333-3333-4333-8333-333333333333"
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`DELETE FROM mesh_pairings`)
	t.Cleanup(func() { db2, _ := sql.Open("pgx", dsn); db2.Exec(`DELETE FROM mesh_pairings`); db2.Close() })
	exec(`INSERT INTO mesh_pairings (id, role, state, peer_name, peer_fingerprint, shared_key, peer_ca, channels) VALUES ($1::uuid, 'issuer', 'active', 'B', $2, 'chave', 'CA', ARRAY['10.0.0.2:443'])`, id, peer)
	exec(`INSERT INTO mesh_relay_peers (pairing_id, aware, services) VALUES ($1::uuid, TRUE, $2::jsonb)`, id,
		`[{"service":"app.c.bnet.com","owner":"C","ownerFingerprint":"`+owner+`"},{"service":"painel.a.bnet.com","owner":"C","ownerFingerprint":"`+owner+`"}]`)

	s := NewService(db, nil, nil)
	s.root = t.TempDir()
	s.pairings = pairing.NewService(db, "", nil)
	allowed := zones.New([]string{"bnet", "a.bnet.com"}, []string{"local.com"})
	all, err := s.complete(context.Background(), nil, allowed, true)
	if err != nil {
		t.Fatal(err)
	}
	// O segundo nome e deste no: nenhum par o pode tomar.
	if len(all) != 1 || all[0].Domain != "app.c.bnet.com" || all[0].Via != "B" || all[0].RelayTo != owner || all[0].Token != pairing.Token(id, "chave") || all[0].PeerCA != peerCAPath(id) {
		t.Fatalf("tuneis = %+v", all)
	}
	if len(all[0].Neighbours.Refused) != 1 || all[0].Neighbours.Refused[0] != "10.0.0.2" {
		t.Fatalf("vizinhos = %+v", all[0].Neighbours)
	}
	if err := tunnels.Upsert(context.Background(), db, all[0]); err != nil {
		t.Fatal(err)
	}
	stored, err := tunnels.List(context.Background(), db)
	if err != nil || len(stored) == 0 || stored[0].Via != "B" {
		t.Fatalf("guardado = %+v, %v", stored, err)
	}
	_ = tunnels.Delete(context.Background(), db, all[0].Domain)
	if none, err := s.complete(context.Background(), nil, allowed, false); err != nil || len(none) != 0 {
		t.Fatalf("a malha sem rececao ganhou tuneis: %+v %v", none, err)
	}
	exec(`UPDATE mesh_pairings SET peer_ca = ''`)
	if none, err := s.complete(context.Background(), nil, allowed, true); err != nil || len(none) != 0 {
		t.Fatalf("sem CA do par nao se confirma quem responde: %+v %v", none, err)
	}
}

// Aceitar so a internet direta nao deixa rede local nem gateway, e o tunel fica;
// sem os dois a aceitarem (ou com um no antigo) nao ha caminho nenhum.
func TestOnlyDirectInternetStillLeads(t *testing.T) {
	tunnel := tunnels.Tunnel{Hops: []string{"10.0.0.2"}, Gateway: "https://outro.exemplo"}
	if got := reachable(tunnel, []string{media.P2P}, true); got.Hops != nil || got.Gateway != "" || !got.Leads() {
		t.Fatal(got)
	}
	if got := reachable(tunnel, []string{media.P2P, media.Network}, false); got.Hops == nil || got.Gateway != "" || got.Direct {
		t.Fatal(got)
	}
	if got := reachable(tunnel, []string{media.P2P}, false); got.Leads() {
		t.Fatal(got)
	}
}
