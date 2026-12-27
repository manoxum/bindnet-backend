// Package live_test poe dois Bindnets a falar um com o outro: o painel de A abre
// terminais no gateway SSH de B, que entra num sshd verdadeiro. Precisa das duas
// bases de teste e de BINDNET_TEST_SSHD (host:porta, utilizador "ana") com a
// chave de BINDNET_TEST_SSHD_KEY (PEM) autorizada; sem isso, salta.
package live_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing/engine"
	"bindnet/backend/internal/pairing/meshssh/gateway"
	"bindnet/backend/internal/pairing/meshssh/records"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/panel"
)

const (
	panelPassword = "senha-do-painel"
	sshPassword   = "senha-do-ssh"
	exposed       = "svc.teste.bnet.com"
)

type bindnet struct {
	*engine.Engine
	mux    *http.ServeMux
	mesh   *httptest.Server // o que o outro no alcanca
	panel  *httptest.Server // o painel, em HTTPS
	audit  *audit.Client
	filter func(http.Handler) http.Handler
}

func administrator() *auth.Administrator {
	salt := []byte("sal-de-teste-123")
	key := append([]byte{}, salt...)
	for range 200_000 { // igual a auth.derivePassword
		mac := hmac.New(sha256.New, []byte(panelPassword))
		mac.Write(key)
		key = mac.Sum(nil)
	}
	return &auth.Administrator{Username: "dono", SaltHex: hex.EncodeToString(salt), HashHex: hex.EncodeToString(key), SecretHex: hex.EncodeToString(salt)}
}

func start(t *testing.T, dsn, fingerprint string) *bindnet {
	t.Helper()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, statement := range []string{`DELETE FROM mesh_pairings`, `DELETE FROM mesh_ssh_gateway`, `DELETE FROM mesh_exposures`, `INSERT INTO mesh_exposures (fqdn, service) VALUES ('` + exposed + `', 'svc.local.com')`, `DELETE FROM discover_node_identity`, `DELETE FROM dns_config WHERE key = 'MESH_MODE'`,
		`INSERT INTO discover_node_identity (id, fingerprint) VALUES (1, '` + fingerprint + `')`} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("CLOVER_DIR", t.TempDir())
	trail, err := audit.Open()
	if err != nil {
		t.Fatal(err)
	}
	b := &bindnet{Engine: engine.New(db, testCA(), nil), mux: http.NewServeMux(), audit: trail, filter: func(h http.Handler) http.Handler { return h }}
	admin := administrator()
	auth.RegisterRoutes(b.mux, admin, trail)
	panel.RegisterRoutes(b.mux, admin, b.Engine, trail)
	b.mesh = httptest.NewServer(http.StripPrefix("/_bindnet/pairing", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/api/mesh/pairing" + r.URL.Path
		b.filter(b.mux).ServeHTTP(w, r)
	})))
	// Um terminal ainda escreve na auditoria depois de o navegador fechar.
	var visits sync.WaitGroup
	b.panel = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		visits.Add(1)
		defer visits.Done()
		b.mux.ServeHTTP(w, r)
	}))
	t.Cleanup(func() { b.panel.Close(); b.mesh.Close(); visits.Wait(); trail.Disconnect(context.Background()) })
	return b
}

// testCA reaproveita o certificado que o httptest traz.
func testCA() string {
	server := httptest.NewTLSServer(nil)
	defer server.Close()
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}))
}

// pair liga A a B, com o SSH de B oferecido a A como no de confianca.
func pair(t *testing.T) (a, b *bindnet, id string) {
	t.Helper()
	dsnA, dsnB, sshd, keyFile := os.Getenv("BINDNET_TEST_DATABASE_URL_A"), os.Getenv("BINDNET_TEST_DATABASE_URL_B"), os.Getenv("BINDNET_TEST_SSHD"), os.Getenv("BINDNET_TEST_SSHD_KEY")
	if dsnA == "" || dsnB == "" || sshd == "" || keyFile == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A/_B e BINDNET_TEST_SSHD/_KEY nao definidos")
	}
	netaddr.IsHostOwn = func(net.IP) bool { return false }
	t.Cleanup(func() { netaddr.IsHostOwn = netaddr.HostOwnIP })
	a, b = start(t, dsnA, strings.Repeat("a", 32)), start(t, dsnB, strings.Repeat("b", 32))
	a.Node.PanelPort, b.Node.PanelPort = port(b.mesh), port(a.mesh)
	ctx := context.Background()
	issued, err := a.Actions.Issue(ctx, "127.0.0.1:8531", nil, model.Terms{Consume: true, OfferEnabled: true, OfferServices: []string{exposed}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Actions.Accept(ctx, issued.ID, model.Terms{Consume: true, OfferEnabled: true, OfferServices: []string{exposed}}); err != nil {
		t.Fatal(err)
	}
	clientKey, err := os.ReadFile(keyFile)
	if err != nil {
		t.Fatal(err)
	}
	hostKey, _ := records.NewKeyPEM()
	if _, err := b.Node.DB.Exec(`INSERT INTO mesh_ssh_gateway (id, host_key, client_key) VALUES (1, $1, $2)`, hostKey, string(clientKey)); err != nil {
		t.Fatal(err)
	}
	b.offer(t, issued.ID, func(*records.SSHPeer) {})
	return a, b, issued.ID
}

func (b *bindnet) offer(t *testing.T, id string, change func(*records.SSHPeer)) {
	t.Helper()
	hash, err := gateway.HashPassword(sshPassword)
	if err != nil {
		t.Fatal(err)
	}
	peer := records.SSHPeer{PairingID: id, Offer: true, Trusted: true, Target: os.Getenv("BINDNET_TEST_SSHD"), Username: "bn-a", PasswordHash: hash, HostUser: "ana"}
	change(&peer)
	if err := records.SavePeer(context.Background(), b.Node.DB, peer); err != nil {
		t.Fatal(err)
	}
}
