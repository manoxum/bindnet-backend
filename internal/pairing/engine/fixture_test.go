package engine

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/pairtest"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func testNode(t *testing.T, dsn, fingerprint, exposed string) (*Engine, *httptest.Server) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, statement := range []string{`DELETE FROM mesh_pairings`, `DELETE FROM mesh_exposures`, `DELETE FROM discover_node_identity`} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO discover_node_identity (id, fingerprint) VALUES (1, $1)`, fingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO mesh_exposures (fqdn, service) VALUES ($1, 'svc.local.com')`, exposed); err != nil {
		t.Fatal(err)
	}
	ca, direct := pairtest.Authority(t)
	s := New(db, ca, nil)
	mux := http.NewServeMux()
	s.RegisterPeerRoutes(mux)
	// O canal direto fala com o nginx do outro no (/_bindnet/pairing).
	server := pairtest.Serve(t, direct, http.StripPrefix("/_bindnet/pairing", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/api/mesh/pairing" + r.URL.Path
		mux.ServeHTTP(w, r)
	})))
	return s, server
}

func port(server *httptest.Server) string { return pairtest.Port(server) }

// confirmBoth: as duas pessoas veem o mesmo codigo e confirmam.
func confirmBoth(t *testing.T, a, b *Engine, id string) {
	t.Helper()
	ctx := context.Background()
	pa, _ := store.Get(ctx, a.Node.DB, id)
	pb, _ := store.Get(ctx, b.Node.DB, id)
	if pa.State != model.StateConfirming || pb.State != model.StateConfirming || pa.Handshake.Code == "" || pa.Handshake.Code != pb.Handshake.Code {
		t.Fatalf("antes de confirmar: A=%s B=%s, codigos iguais=%v", pa.State, pb.State, pa.Handshake.Code == pb.Handshake.Code)
	}
	for _, one := range []*Engine{a, b} {
		if _, err := one.Actions.Confirm(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
}

func authorizeAs(s *Engine, token, host, ip string) bool {
	r := httptest.NewRequest("GET", "/api/mesh/pairing/authorize", nil)
	r.Header.Set(signing.HeaderToken, token)
	r.Header.Set("X-Original-Host", host)
	r.Header.Set("X-Original-IP", ip)
	return s.Gate.Authorize(context.Background(), r)
}

func pairedNodes(t *testing.T) (a, b *Engine, id string, serverB *httptest.Server) {
	dsnA, dsnB := os.Getenv("BINDNET_TEST_DATABASE_URL_A"), os.Getenv("BINDNET_TEST_DATABASE_URL_B")
	if dsnA == "" || dsnB == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A/_B nao definidos")
	}
	netaddr.IsHostOwn = func(net.IP) bool { return false }
	t.Cleanup(func() { netaddr.IsHostOwn = netaddr.HostOwnIP })
	var serverA *httptest.Server
	a, serverA = testNode(t, dsnA, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "flowcore.a.bnet.com")
	b, serverB = testNode(t, dsnB, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "app.b.bnet.com")
	a.Node.PanelPort, b.Node.PanelPort = port(serverB), port(serverA)
	ctx := context.Background()
	issued, err := a.Actions.Issue(ctx, "127.0.0.1:8531", nil, model.Terms{OfferEnabled: true, OfferServices: []string{"flowcore.a.bnet.com"}, Consume: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Actions.Accept(ctx, issued.ID, model.Terms{OfferEnabled: true, OfferServices: []string{"app.b.bnet.com"}, Consume: true}); err != nil {
		t.Fatal(err)
	}
	confirmBoth(t, a, b, issued.ID)
	return a, b, issued.ID, serverB
}

func setChannels(t *testing.T, s *Engine, id string, channels ...string) {
	p, err := store.Get(context.Background(), s.Node.DB, id)
	if err != nil {
		t.Fatal(err)
	}
	p.Channels = channels
	if err := store.Save(context.Background(), s.Node.DB, p); err != nil {
		t.Fatal(err)
	}
}

// serveOn publica um handler num IP de loopback (porta do painel do outro).
func serveOn(t *testing.T, ip, port string, handler http.Handler) {
	listener, err := net.Listen("tcp", ip+":"+port)
	if err != nil {
		t.Skipf("sem %s: %v", ip, err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)
}

// checkServicesChannel: o que o agente traz dos celulares chega ao nginx com o
// endereco deste computador. So conta como local o que nao veio pelo canal dos
// emparelhados; por ele, cada site continua a pedir o token e a oferta.
func checkServicesChannel(t *testing.T, s *Engine, token string) {
	t.Helper()
	netaddr.IsHostOwn = func(net.IP) bool { return true }
	defer func() { netaddr.IsHostOwn = func(net.IP) bool { return false } }()
	ask := func(token, host, tlsName string) bool {
		r := httptest.NewRequest("GET", "/api/mesh/pairing/authorize", nil)
		r.Header.Set(signing.HeaderToken, token)
		r.Header.Set("X-Original-Host", host)
		r.Header.Set("X-Original-IP", "10.91.0.1")
		r.Header.Set("X-Bindnet-TLS-Name", tlsName)
		return s.Gate.Authorize(context.Background(), r)
	}
	if !ask("", "outro.a.bnet.com", "outro.a.bnet.com") || !ask("", "outro.a.bnet.com", "") {
		t.Fatal("o browser deste computador tem de passar sem token")
	}
	if ask("", "outro.a.bnet.com", netaddr.DirectDomain) || ask(token, "outro.a.bnet.com", netaddr.DirectDomain) {
		t.Fatal("pelo canal dos emparelhados passou um nome que nao foi oferecido")
	}
	if !ask(token, "app.a.bnet.com", netaddr.DirectDomain) {
		t.Fatal("pelo canal dos emparelhados, o nome oferecido tem de passar com o token")
	}
}
