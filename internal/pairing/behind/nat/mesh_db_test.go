package nat

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"os"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/dht/dhttest"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/meet"
	"bindnet/backend/internal/pairing/meet/byid"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/path"
	"bindnet/backend/internal/pairing/punch/punchtest"
	"bindnet/backend/internal/pairing/store"
)

const (
	third  = "cccccccccccccccccccccccccccccccc"
	fourth = "dddddddddddddddddddddddddddddddd"
)

// chain faz A, B, C e D, com A e D atras de NAT simetrico (nunca se furam um ao outro), a DHT
// vazia, e so os vizinhos emparelhados. Devolve os nos e os emparelhamentos A-B, B-C e C-D.
func chain(t *testing.T) (nodes [4]*side, ids [3]string) {
	var dsn [4]string
	for i, name := range []string{"A", "B", "C", "D"} {
		if dsn[i] = os.Getenv("BINDNET_TEST_DATABASE_URL_" + name); dsn[i] == "" {
			t.Skip("BINDNET_TEST_DATABASE_URL_A a _D nao definidos")
		}
	}
	netaddr.IsHostOwn = func(net.IP) bool { return false }
	t.Cleanup(func() { netaddr.IsHostOwn = netaddr.HostOwnIP })
	wire(t, "ninguem", "")
	world, dht := punchtest.New(stunA, stunB), dhttest.New()
	for i, one := range []struct {
		print, fqdn, public string
		kind                punchtest.Kind
	}{
		{front, "flowcore.a.bnet.com", "203.0.113.7", punchtest.Symmetric},
		{back, "app.b.bnet.com", "198.51.100.9", punchtest.Open},
		{third, "app.c.bnet.com", "198.51.100.10", punchtest.Open},
		{fourth, "app.d.bnet.com", "203.0.113.8", punchtest.Symmetric},
	} {
		s := newSide(t, dsn[i], one.print, one.fqdn)
		nodes[i] = s
		if _, err := s.Node.DB.Exec(`DELETE FROM panel_config WHERE key IN ('pairing_direct_links', 'pairing_find_by_id')`); err != nil {
			t.Fatal(err)
		}
		if err := s.Meet.SetDiscoverable(context.Background(), true); err != nil {
			t.Fatal(err)
		}
		s.Node.PanelPort, s.Node.Ways.SealedPort, s.Node.Tunnels.Edge = "1", "1", s.tls.Listener.Addr().String()
		s.Meet.Server = func(context.Context) (string, error) { return stunA, nil }
		s.Meet.Resolve = func(context.Context, string) ([]netip.AddrPort, error) {
			return []netip.AddrPort{netip.MustParseAddrPort(stunA), netip.MustParseAddrPort(stunB)}, nil
		}
		s.Meet.Listen = func(int) (net.PacketConn, error) { return world.Listen(one.public, one.kind), nil }
		s.Meet.Tune = func(f *byid.Finder) {
			f.Listen = func() (net.PacketConn, error) { return dht.Listen(netip.MustParseAddrPort(one.public + ":1111")), nil }
			f.Bootstrap = func(context.Context) []netip.AddrPort { return nil }
			f.DirectFirst = time.Second
		}
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { s.Meet.Run(ctx); close(done) }()
		t.Cleanup(func() { stop(); <-done; time.Sleep(50 * time.Millisecond) })
	}
	for i := range ids {
		asks, gets := nodes[i], nodes[i+1]
		if i == 2 { // o simetrico e que procura o aberto
			asks, gets = gets, asks
		}
		id := reaches(t, asks, paste(t, asks, gets, own(t, asks)), meet.Asked).PairingID
		confirm(t, asks, gets, id)
		until(t, "os vizinhos nao ficaram ligados", func() bool { return asks.Meet.Direct(id) && gets.Meet.Direct(id) })
		ids[i] = id
	}
	return nodes, ids
}

// A chega a D por B e C, emparelha-se com ele e usa um servico dele. Quem esta pelo meio nao
// ganha nada; a ligacao conta como gateway, nunca como direta, e acaba com a de B e C.
func TestANodeIsReachedThroughTheMesh(t *testing.T) {
	ctx := context.Background()
	nodes, ids := chain(t)
	a, b, c, d := nodes[0], nodes[1], nodes[2], nodes[3]
	m, err := a.Meet.StartByID(ctx, bindnetid.Of(fourth), terms("flowcore.a.bnet.com"))
	if err != nil {
		t.Fatal(err)
	}
	id := reaches(t, a, m.ID, meet.Asked).PairingID
	confirm(t, a, d, id)
	// Os dois lados ficam a saber que foi pela malha, e o que mais se tentou.
	for name, s := range map[string]*side{"emissor": a, "recetor": d} {
		if way := state(t, s, id).Handshake.Way; way == nil || way.Used != path.Mesh || len(way.Tries) < 2 {
			t.Fatalf("caminho no %s: %+v", name, way)
		}
	}
	until(t, "a ligacao pela malha nao ficou pronta", func() bool { return a.Meet.Up(id) && d.Meet.Up(id) })
	if a.Meet.Direct(id) || d.Meet.Direct(id) {
		t.Fatal("passou por direta")
	}
	if status := ask(t, a, state(t, a, id), "app.d.bnet.com"); status != http.StatusOK || d.medium != media.Gateway {
		t.Fatal("a nao usa o servico de d", status, d.medium)
	}
	for _, s := range []*side{b, c} {
		if _, err := store.Get(ctx, s.Node.DB, id); err == nil {
			t.Fatal("quem esta pelo meio ficou com o emparelhamento")
		}
	}
	// Sem C no caminho, a ligacao que ele levava acaba.
	if _, err := b.Actions.End(ctx, ids[1]); err != nil {
		t.Fatal(err)
	}
	until(t, "a ligacao ficou depois de revogado o caminho", func() bool { return !a.Meet.Up(id) && !d.Meet.Up(id) })
}

// Com «Encontrar pelo ID» desligado em B, B nem responde nem leva nada.
func TestANodeThatDoesNotHelpIsNotAPath(t *testing.T) {
	nodes, _ := chain(t)
	if err := nodes[1].Meet.SetDiscoverable(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stream, _, _, err := nodes[0].Across.Ask(ctx, bindnetid.Of(fourth), netip.AddrPort{})
	if err == nil {
		stream.Close()
		t.Fatal("B ajudou sem o dono querer")
	}
}
