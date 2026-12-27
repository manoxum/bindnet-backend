package pairing

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/reach"
)

const pathsID = "11111111-2222-4333-8444-555555555555"

// far e um no que muda de protocolo, ou recusa com o estado e o cabecalho dados.
type far struct {
	*httptest.Server
	asked  atomic.Int32
	status int
	final  bool
}

func newFar(t *testing.T) *far {
	f := &far{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		f.asked.Add(1)
		if f.status != 0 {
			if f.final {
				w.Header().Set(HeaderFinal, pathsID)
			}
			w.WriteHeader(f.status)
			return
		}
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			_, _ = conn.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: ensaio\r\n\r\n"))
			t.Cleanup(func() { conn.Close() })
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *far) dial(ctx context.Context) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "tcp", f.Listener.Addr().String())
}

// overInternet faz de internet direta; sem no, nao ha.
type overInternet struct {
	Direct
	to *far
}

func (o overInternet) Dial(ctx context.Context, _ Pairing) (net.Conn, error) {
	if o.to == nil {
		return nil, ErrNoDirect
	}
	return o.to.dial(ctx)
}

// lan: os enderecos 192.0.2.x calam-se; os 198.51.100.x sao o no dado.
func lan(t *testing.T, near *far) {
	before := reach.Dial
	reach.Dial = func(ctx context.Context, _, address string) (net.Conn, error) {
		if near != nil && strings.HasPrefix(address, "198.51.100.") {
			return near.dial(ctx)
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	netaddr.IsHostOwn = func(net.IP) bool { return false }
	t.Cleanup(func() { reach.Dial, netaddr.IsHostOwn = before, netaddr.HostOwnIP })
}

func dialAny(s *Service, channels ...string) (time.Duration, error) {
	started := time.Now()
	stream, err := s.DialAny(context.Background(), Pairing{ID: pathsID, SharedKey: "aabb", Channels: channels}, "/folder/x", "ensaio", 5*time.Second)
	if err == nil {
		stream.Close()
	}
	return time.Since(started), err
}

func TestDeadAddressesDoNotHideTheDirectInternet(t *testing.T) {
	for _, dead := range []int{1, 4, 8} {
		lan(t, nil)
		internet, s := newFar(t), NewService(nil, "", nil)
		s.SetDirect(overInternet{to: internet})
		var channels []string
		for i := range dead {
			channels = append(channels, fmt.Sprintf("192.0.2.%d:8531", i+1))
		}
		if took, err := dialAny(s, channels...); err != nil || took > 2*time.Second {
			t.Fatalf("%d mortos: %v ao fim de %v", dead, err, took)
		}
		// Ja se sabe que nao respondem: a seguir nao se espera por eles.
		if took, err := dialAny(s, channels...); err != nil || took > reach.Wait/2 {
			t.Fatalf("%d mortos, segunda vez: %v ao fim de %v", dead, err, took)
		}
		if got := internet.asked.Load(); got != 2 {
			t.Fatalf("%d pedidos para duas ligacoes", got)
		}
	}
}

func TestOneRequestAtATimeAndTheLastResort(t *testing.T) {
	near := newFar(t)
	lan(t, near)
	s := NewService(nil, "", nil)
	s.SetDirect(overInternet{})
	// Dois enderecos do mesmo no: ligam os dois, so um recebe o pedido.
	if _, err := dialAny(s, "198.51.100.1:8531", "198.51.100.2:8531"); err != nil || near.asked.Load() != 1 {
		t.Fatal(err, near.asked.Load())
	}
	// Falhou ha pouco, mas nao ha mais nada: volta a tentar-se.
	s.lan.Miss("198.51.100.1:8531")
	if _, err := dialAny(s, "198.51.100.1:8531"); err != nil || near.asked.Load() != 2 {
		t.Fatal("ficou sem tentar nada", err)
	}
}

// Uma recusa so para tudo quando e mesmo do outro no e vale por qualquer caminho.
func TestOnlyAFinalRefusalStops(t *testing.T) {
	near, internet := newFar(t), newFar(t)
	lan(t, near)
	s := NewService(nil, "", nil)
	s.SetDirect(overInternet{to: internet})
	near.status, near.final = http.StatusGone, true
	if _, err := dialAny(s, "198.51.100.1:8531"); PeerStatus(err) != http.StatusGone || internet.asked.Load() != 0 {
		t.Fatal(err, internet.asked.Load())
	}
	// Este meio nao, ou outro servidor que ficou com o endereco.
	near.status, near.final = http.StatusForbidden, false
	if _, err := dialAny(s, "198.51.100.1:8531"); err != nil || internet.asked.Load() != 1 {
		t.Fatal(err, internet.asked.Load())
	}
}
