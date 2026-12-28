package nat

import (
	"context"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/meet"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/punch/punchtest"
)

// stops param o encontro de cada no.
var stops = map[*side]func(){}

func stopOf(s *side) func() { return stops[s] }

var worlds = map[*side]*punchtest.Internet{}

const stunA, stunB = "192.0.2.53:3478", "192.0.2.54:3478"

// far junta dois nos que so tem o endereco P2P um do outro, cada um atras do seu NAT, numa
// internet em memoria.
func far(t *testing.T, kindA, kindB punchtest.Kind) (a, b *side, restart func(*side)) {
	dsnA, dsnB := os.Getenv("BINDNET_TEST_DATABASE_URL_A"), os.Getenv("BINDNET_TEST_DATABASE_URL_B")
	if dsnA == "" || dsnB == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A/_B nao definidos")
	}
	netaddr.IsHostOwn = func(net.IP) bool { return false }
	t.Cleanup(func() { netaddr.IsHostOwn = netaddr.HostOwnIP })
	wire(t, "ninguem", "") // so a internet em memoria
	world := punchtest.New(stunA, stunB)
	a, b = newSide(t, dsnA, front, "flowcore.a.bnet.com"), newSide(t, dsnB, back, "app.b.bnet.com")
	worlds[a] = world
	run := func(s *side, public string, kind punchtest.Kind) {
		s.Meet.Server = func(context.Context) (string, error) { return stunA, nil }
		s.Meet.Resolve = func(context.Context, string) ([]netip.AddrPort, error) {
			return []netip.AddrPort{netip.MustParseAddrPort(stunA), netip.MustParseAddrPort(stunB)}, nil
		}
		s.Meet.Listen = func(int) (net.PacketConn, error) { return world.Listen(public, kind), nil }
		ctx, stop := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { s.Meet.Run(ctx); close(done) }()
		stops[s] = func() { stop(); <-done }
	}
	for s, one := range map[*side]struct {
		public string
		kind   punchtest.Kind
	}{a: {"203.0.113.7", kindA}, b: {"198.51.100.9", kindB}} {
		if _, err := s.Node.DB.Exec(`DELETE FROM panel_config WHERE key = 'pairing_direct_links'`); err != nil {
			t.Fatal(err)
		}
		s.Node.PanelPort, s.Node.Ways.SealedPort, s.Node.Tunnels.Edge = "1", "1", s.tls.Listener.Addr().String()
		run(s, one.public, one.kind)
	}
	t.Cleanup(func() {
		for s, stop := range stops {
			stop()
			delete(stops, s)
		}
		time.Sleep(200 * time.Millisecond)
	})
	return a, b, func(s *side) {
		stops[s]()
		old := s.Meet
		s.Meet = &meet.Service{Node: old.Node, Behind: old.Behind, Issue: old.Issue}
		if s == a {
			run(s, "203.0.113.7", kindA)
		} else {
			run(s, "198.51.100.9", kindB)
		}
	}
}

func paste(t *testing.T, at, other *side, service string) string {
	t.Helper()
	address, err := other.Meet.Address(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m, err := at.Meet.Start(context.Background(), address, terms(service))
	if err != nil {
		t.Fatal(err)
	}
	return m.ID
}

func reaches(t *testing.T, s *side, meeting, want string) meet.View {
	t.Helper()
	until(t, "o encontro nao chegou a "+want, func() bool { m, _ := s.Meet.Meeting(meeting); return m.State == want && m.PairingID != "" })
	m, _ := s.Meet.Meeting(meeting)
	return m
}

// Os dois colam o endereco do outro, sem gateway nenhum: pedem, aceitam, confirmam o codigo
// e usam os servicos um do outro. Reiniciado um deles, voltam a encontrar-se sozinhos.
func TestTwoNodesPairByTheirP2PAddresses(t *testing.T) {
	ctx := context.Background()
	a, b, restart := far(t, punchtest.Restricted, punchtest.Restricted)
	ma := paste(t, a, b, "flowcore.a.bnet.com")
	time.Sleep(1500 * time.Millisecond)
	if m, _ := a.Meet.Meeting(ma); m.State != meet.Seeking {
		t.Fatalf("com o NAT de b fechado nao se passava: %+v", m)
	}
	mb := paste(t, b, a, "app.b.bnet.com")
	id := reaches(t, a, ma, meet.Asked).PairingID
	if got := reaches(t, b, mb, meet.Received).PairingID; got != id {
		t.Fatal("houve dois pedidos", id, got)
	}
	pairOver(t, a, b, id)
	t.Log(took(t, a, state(t, a, id)))
	restart(b)
	linked(t, a, b, id)

	if _, err := a.Actions.End(ctx, id); err != nil {
		t.Fatal(err)
	}
	until(t, "b nao soube da revogacao", func() bool { return state(t, b, id).State == model.StateRevokedRemote })
	until(t, "a ligacao ficou aberta depois da revogacao", func() bool { return !a.Meet.Up(id) && !b.Meet.Up(id) })
}
