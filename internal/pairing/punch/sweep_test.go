package punch

import (
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/punch/punchtest"
)

func TestAroundCoversTheBlockOnce(t *testing.T) {
	for _, port := range []uint16{1024, 31779, 65535} {
		seen := map[uint16]bool{}
		for _, one := range around(port) {
			if seen[one] || one == port || one < lowest {
				t.Fatal("porta repetida ou proibida", port, one)
			}
			seen[one] = true
		}
		for one := int(port) / block * block; one < int(port)/block*block+block; one++ {
			if one >= lowest && one != int(port) && !seen[uint16(one)] {
				t.Fatal("falta a porta", one)
			}
		}
	}
}

// Um par desligado, que se procura sem fim, nao impede a varredura a quem procura este no.
func TestALostPeerDoesNotStarveTheOthers(t *testing.T) {
	world := punchtest.New("192.0.2.53:3478")
	wire := &counted{PacketConn: world.Listen("203.0.113.7", punchtest.Open), ports: map[string]map[int]bool{}}
	s := &Socket{Listening: func() bool { return false }, Known: func(netip.AddrPort) bool { return false }, Accepted: func(*Conn) {}}
	if err := s.Start(wire); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.steady.Store(true)
	every := func() time.Duration { return time.Second }
	go func() { _, _ = s.Again(t.Context(), netip.MustParseAddrPort("198.51.100.1:40000"), every) }()
	time.Sleep(200 * time.Millisecond)
	go func() { _, _ = s.Answer(t.Context(), netip.MustParseAddrPort("198.51.100.2:40000"), every) }()
	for end := time.Now().Add(30 * time.Second); wire.to("198.51.100.2") < 100; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("quem procura este no ficou sem a varredura")
		}
	}
}

// counted lembra a que portas de cada IP se bateu.
type counted struct {
	net.PacketConn
	mu    sync.Mutex
	ports map[string]map[int]bool
}

func (c *counted) WriteTo(b []byte, to net.Addr) (int, error) {
	at := to.(*net.UDPAddr)
	c.mu.Lock()
	if c.ports[at.IP.String()] == nil {
		c.ports[at.IP.String()] = map[int]bool{}
	}
	c.ports[at.IP.String()][at.Port] = true
	c.mu.Unlock()
	return c.PacketConn.WriteTo(b, to)
}

func (c *counted) to(ip string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.ports[ip])
}
