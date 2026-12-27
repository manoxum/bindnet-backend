package ways

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"sync/atomic"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/reach"
)

const (
	// aloneKey diz que o teste corre num contentor sem rede e com NET_ADMIN.
	aloneKey = "BINDNET_TEST_ALONE"
	lanIP    = "192.0.2.7"
)

func ip(t *testing.T, args ...string) {
	t.Helper()
	if output, err := exec.Command("ip", args...).CombinedOutput(); err != nil {
		t.Fatalf("ip %v: %v %s", args, err, output)
	}
}

// relayTo entrega a address o que chega a listener.
func relayTo(listener net.Listener, address string) {
	for {
		near, err := listener.Accept()
		if err != nil {
			return
		}
		far, err := net.Dial("tcp", address)
		if err != nil {
			near.Close()
			continue
		}
		go io.Copy(far, near)
		go io.Copy(near, far)
	}
}

func within(limit time.Duration, w *Ways, p model.Pairing, method string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	request, _ := http.NewRequestWithContext(ctx, method, "https://x/a", nil)
	response, err := w.Carry(p, service, request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	return string(body), err
}

// Ao sair da rede local ninguem recusa nem fecha nada: os pacotes deixam so de
// chegar. O pedido seguinte tem de seguir pela internet direta em segundos, e o que
// muda dados nao se faz duas vezes.
func TestLeavingTheLocalNetwork(t *testing.T) {
	if os.Getenv(aloneKey) == "" {
		t.Skip(aloneKey + " nao definido: so numa rede a parte, onde se pode tirar um endereco")
	}
	netaddr.IsHostOwn = func(net.IP) bool { return false }
	for method, repeat := range map[string]bool{"GET": true, "POST": false} {
		ip(t, "addr", "add", lanIP+"/32", "dev", "lo")
		p := newPeer(t, lanIP+":8531")
		near, away := p.Edge(t, false, p), p.Edge(t, false, p)
		_, port, _ := net.SplitHostPort(near.Listener.Addr().String())
		listener, err := net.Listen("tcp", lanIP+":"+port)
		if err != nil {
			t.Fatal(err)
		}
		go relayTo(listener, near.Listener.Addr().String())
		var direct atomic.Int32
		w := &Ways{SealedPort: port, Internet: func(ctx context.Context, _ model.Pairing) (net.Conn, error) {
			direct.Add(1)
			return reach.Dial(ctx, "tcp", away.Listener.Addr().String())
		}}
		if body, err := get(w, p.pair, "GET"); err != nil || body != "ola" || direct.Load() != 0 {
			t.Fatal(body, err)
		}
		ip(t, "addr", "del", lanIP+"/32", "dev", "lo")
		calls, started := p.calls.Load(), time.Now()
		body, err := within(20*time.Second, w, p.pair, method)
		t.Logf("%s respondido ao fim de %v: %q %v", method, time.Since(started), body, err)
		if took := time.Since(started); took > 9*time.Second {
			t.Errorf("%s ficou %v numa ligacao morta", method, took)
		}
		if repeat && (err != nil || body != "ola") || !repeat && (!errors.Is(err, ErrMaybeDone) || p.calls.Load() != calls) {
			t.Errorf("%s: %q %v, %d pedidos a mais", method, body, err, p.calls.Load()-calls)
		}
		if body, err := within(9*time.Second, w, p.pair, method); err != nil || body != "ola" {
			t.Errorf("%s seguinte: %q %v", method, body, err)
		}
	}
}

// Quando os enderecos deste computador mudam, o pedido seguinte ja nao usa a ligacao
// que ficou parada, nem se fia no canal que servia.
func TestMovingClosesIdleLinks(t *testing.T) {
	p := newPeer(t, lanIP+":8531")
	server := p.Edge(t, false, p)
	var opened atomic.Int32
	before := reach.Dial
	reach.Dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
		opened.Add(1)
		return before(ctx, network, server.Listener.Addr().String())
	}
	netaddr.IsHostOwn = func(net.IP) bool { return false }
	var home atomic.Bool
	netaddr.SetHost(func(context.Context, string) (netaddr.HostInfo, error) {
		return netaddr.HostInfo{Addresses: []string{map[bool]string{false: "192.0.2.20", true: "198.51.100.20"}[home.Load()]}}, nil
	})
	t.Cleanup(func() { reach.Dial, netaddr.IsHostOwn = before, netaddr.HostOwnIP; netaddr.SetHost(nil) })
	w := &Ways{}
	ask := func() int32 {
		if _, err := get(w, p.pair, http.MethodGet); err != nil {
			t.Fatal(err)
		}
		return opened.Load()
	}
	go w.Watch(t.Context(), 10*time.Millisecond)
	first := ask()
	time.Sleep(100 * time.Millisecond)
	if ask() != first {
		t.Fatal("sem a rede mudar abriu outra ligacao")
	}
	home.Store(true)
	time.Sleep(100 * time.Millisecond)
	if got := ask(); got != first+2 { // a prova do endereco e a ligacao
		t.Fatalf("%d ligacoes depois de mudar de rede, %d antes", got, first)
	}
}
