package again

import (
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/meet/byid"
	"bindnet/backend/internal/pairing/reverse"
)

// finder nao tem UDP: nem DHT nem furo. So a malha serve.
func finder(t *testing.T, fingerprint string) *byid.Finder {
	f := &byid.Finder{
		Me: func(context.Context) (reverse.Hello, error) {
			return reverse.Hello{Fingerprint: fingerprint, NodeName: "no"}, nil
		},
		Met: func(byid.Met) {},
		Punch: func(context.Context) (byid.Seeker, netip.AddrPort, error) {
			return nil, netip.AddrPort{}, errors.New("sem UDP")
		},
		Listen:    func() (net.PacketConn, error) { return nil, errors.New("sem UDP") },
		Bootstrap: func(context.Context) []netip.AddrPort { return nil },
		WatchEach: time.Second, SearchEach: time.Second, Settle: 50 * time.Millisecond, Span: time.Second,
	}
	f.Sync(t.Context(), true)
	return f
}

// Um par sem endereco conhecido, e sem UDP, volta a encontrar-se pelo ID atraves da malha.
// Quem so aceita a internet direta nao fica com essa ligacao.
func TestAPeerIsFoundAgainByItsID(t *testing.T) {
	ana, rui := strings.Repeat("a", 32), strings.Repeat("b", 32)
	for _, relays := range []bool{true, false} {
		near, far := finder(t, ana), finder(t, rui)
		near.Via = func(context.Context, string, netip.AddrPort) (io.ReadWriteCloser, netip.AddrPort, bool, error) {
			one, two := net.Pipe()
			go far.Called(two, netip.AddrPort{})
			return one, netip.AddrPort{}, true, nil
		}
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		conn, met := Peer{Fingerprint: rui, Finder: near, Relays: func() bool { return relays }, Wants: func() bool { return true }}.Round(ctx)
		if conn != nil || (met != nil) != relays {
			t.Fatal(relays, conn, met)
		}
		if met != nil && (met.Peer.Fingerprint != rui || !met.Conn.Relayed()) {
			t.Fatal(met.Peer)
		}
	}
}
