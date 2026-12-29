package e2e_test

import (
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/engine"
	"bindnet/backend/internal/pairing/meet/phones"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/sealed/sealedtest"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const computerID, phoneID = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

// newComputer e um no com o canal direto do seu nginx, que leva a API entre nos.
func newComputer(t *testing.T, dsn string) *engine.Engine {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, statement := range []string{`DELETE FROM mesh_pairings`, `DELETE FROM panel_config WHERE key = 'pairing_direct_links'`,
		`DELETE FROM discover_node_identity`, `INSERT INTO discover_node_identity (id, fingerprint) VALUES (1, '` + computerID + `')`} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	authority := sealedtest.New(t)
	computer := engine.New(db, authority.PEM, nil)
	mux := http.NewServeMux()
	computer.RegisterPeerRoutes(mux)
	edge := authority.Edge(t, false, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, port, _ := net.SplitHostPort(r.RemoteAddr)
		r.URL.Path = "/api/mesh/pairing" + strings.TrimPrefix(r.URL.Path, "/_bindnet/pairing")
		r.Header.Set("X-Bindnet-Channel", "direct")
		r.Header.Set("X-Forwarded-For", host)
		r.Header.Set("X-Original-Port", port)
		mux.ServeHTTP(w, r)
	}))
	computer.Node.PanelPort, computer.Node.Tunnels.Edge = "1", edge.Listener.Addr().String()
	return computer
}

// O telefone verdadeiro contra o backend: calado sem QR; com ele a mostra, liga-se; ja
// emparelhado, so a batida assinada abre, e por dentro vai o TLS do computador; revogado,
// volta o silencio.
func TestAPhoneByTheP2PAddress(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" || os.Getenv("BINDNET_PHONE_PROBE") == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A ou BINDNET_PHONE_PROBE nao definidos")
	}
	ctx := context.Background()
	computer := newComputer(t, dsn)
	stun := stunAt(t)
	computer.Meet.Server = func(context.Context) (string, error) { return stun, nil }
	computer.Meet.Resolve = func(context.Context, string) ([]netip.AddrPort, error) {
		return []netip.AddrPort{netip.MustParseAddrPort(stun)}, nil
	}
	running, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { computer.Meet.Run(running); close(done) }()
	t.Cleanup(func() { stop(); <-done; time.Sleep(200 * time.Millisecond) })

	const hello = `{"fingerprint":"` + phoneID + `","nodeName":"Telefone","phone":true}`
	address := computer.Meet.Invite(ctx)
	if address == "" {
		t.Fatal("o QR ficou sem endereco P2P")
	}
	computer.Meet.Hide()
	if phone(t, address, "-", hello, 4*time.Second) != nil {
		t.Fatal("sem QR a mostra, atendeu um desconhecido")
	}
	address = computer.Meet.Invite(ctx) // fechada a janela, o socket pode ter mudado
	shown := phone(t, address, "-", hello, 8*time.Second)
	if shown == nil {
		t.Fatal("com o QR a mostra, o telefone nao ligou")
	}
	if response := get(t, shown(), "/identity", nil, ""); response.StatusCode != http.StatusOK {
		t.Fatal("identidade", response.Status)
	}

	shared := strings.Repeat("0a1b2c3d", 8)
	paired := model.Pairing{ID: model.NewID(), Role: model.RoleReceiver, State: model.StateActive, PeerFingerprint: phoneID, PeerName: "Telefone",
		SharedKey: shared, Mobile: true, OfferEnabled: true, SignatureVersion: signing.ProtocolVersion}
	if err := store.Save(ctx, computer.Node.DB, paired); err != nil {
		t.Fatal(err)
	}
	computer.Meet.PhoneAsked(paired.ID)
	if phone(t, address, "-", hello, 4*time.Second) != nil {
		t.Fatal("depois do pedido, continuou a atender desconhecidos")
	}
	time.Sleep(6 * time.Second) // o backend le os telefones
	key, ok := phoneKey(shared)
	if !ok {
		t.Fatal("chave")
	}
	signed := phone(t, address, key, hello, 10*time.Second)
	if signed == nil {
		t.Fatal("o telefone emparelhado nao voltou a ligar")
	}
	self := paired
	self.Role = model.RoleIssuer // quem assina e o telefone
	conn := signed()
	if response := get(t, conn, "/"+paired.ID+"/sealed", &self, "bindnet-sealed"); response.StatusCode != http.StatusSwitchingProtocols {
		body, _ := io.ReadAll(response.Body)
		t.Fatal("fio selado", response.Status, string(body))
	}
	secured := tls.Client(conn, &tls.Config{InsecureSkipVerify: true, ServerName: netaddr.DirectDomain})
	if response := get(t, secured, "/"+paired.ID+"/status", &self, ""); response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatal("estado por dentro do TLS", response.Status, string(body))
	}
	if _, err := computer.Node.DB.Exec(`UPDATE mesh_pairings SET state = $2 WHERE id = $1::uuid`, paired.ID, model.StateRevokedLocal); err != nil {
		t.Fatal(err)
	}
	time.Sleep(6 * time.Second)
	if phone(t, address, key, hello, 4*time.Second) != nil {
		t.Fatal("revogado, o telefone ainda entra")
	}
}

// phoneKey e a chave das batidas em hex, como o app a da a biblioteca.
func phoneKey(shared string) (string, bool) {
	key, ok := phones.Key(shared)
	return hex.EncodeToString(key), ok
}
