package punch

import (
	"net/netip"
	"testing"

	"bindnet/backend/internal/pairing/punch/punchtest"
)

// Um segundo destino calado (uma rede que deita fora a porta 53) nao pode impedir de saber
// o feitio do NAT: sem isso o lado estavel nunca varria.
func TestMappingTriesTheNextServerWhenOneIsSilent(t *testing.T) {
	servers := []netip.AddrPort{
		netip.MustParseAddrPort("192.0.2.53:3478"),
		netip.MustParseAddrPort("192.0.2.53:53"),
		netip.MustParseAddrPort("192.0.2.54:3478"),
	}
	world := punchtest.New("192.0.2.53:3478", "192.0.2.54:3478")
	for address, kind := range map[string]punchtest.Kind{"203.0.113.7": punchtest.Open, "203.0.113.8": punchtest.Symmetric} {
		s := &Socket{Listening: func() bool { return false }, Known: func(netip.AddrPort) bool { return false }, Accepted: func(*Conn) {}}
		if err := s.Start(world.Listen(address, kind)); err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if !s.Stale() {
			t.Fatal("ainda nao se perguntou nada")
		}
		changes, known := s.Mapping(t.Context(), servers)
		symmetric := kind == punchtest.Symmetric
		if !known || changes != symmetric || s.Stale() || s.Steady() == symmetric {
			t.Fatal("feitio do NAT mal lido", address, changes, known, s.Steady())
		}
	}
}
