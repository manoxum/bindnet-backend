package peerca

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// A CA de um no emparelhado vem da linha do emparelhamento; a de um no visto
// so nas rotas fica vazia.
func TestKnownPeerHostsCarryTheStoredCA(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`DELETE FROM mesh_pairings`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO mesh_pairings (id, role, state, peer_fingerprint, peer_name, shared_key, peer_ca, peer_gateway, channels)
		VALUES ('41111111-2222-4333-8444-555555555555'::uuid, 'receiver', 'active', $1, 'Escritorio', $2, 'CA-DO-PAR', 'https://No.Example.com', ARRAY['192.168.7.9:8090'])`,
		strings.Repeat("3", 16), strings.Repeat("ab", 32)); err != nil {
		t.Fatal(err)
	}
	known, err := knownPeerHosts(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	if known["192.168.7.9"] != "CA-DO-PAR" || known["https://no.example.com"] != "CA-DO-PAR" {
		t.Fatalf("CA do emparelhamento em falta: %v", known)
	}
}
