package ways

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/reach"
	"bindnet/backend/internal/pairing/sealed/sealedtest"
	"bindnet/backend/internal/pairing/signing"
)

const (
	pairID  = "11111111-2222-4333-8444-555555555555"
	service = "app.ana.bnet.com"
)

// peer e outro no; got e o ultimo pedido que lhe chegou.
type peer struct {
	*sealedtest.Authority
	pair  model.Pairing
	got   *http.Request
	calls atomic.Int32
}

func newPeer(t *testing.T, channels ...string) *peer {
	authority := sealedtest.New(t)
	return &peer{Authority: authority, pair: model.Pairing{ID: pairID, SharedKey: strings.Repeat("ab", 32), PeerCA: authority.PEM, PeerName: "Ana", Channels: channels}}
}

func (p *peer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.calls.Add(1)
	if r.URL.Path == "/_bindnet/sealed" { // so um no antigo deixa chegar aqui
		http.NotFound(w, r)
		return
	}
	p.got = r
	_, _ = io.WriteString(w, "ola")
}

// network liga cada endereco (host:porta) a um servidor; os outros nao respondem.
func network(t *testing.T, servers map[string]*httptest.Server) {
	before := reach.Dial
	reach.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if server := servers[address]; server != nil {
			return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
		}
		return nil, errors.New("ninguem em " + address)
	}
	netaddr.IsHostOwn = func(net.IP) bool { return false }
	t.Cleanup(func() { reach.Dial, netaddr.IsHostOwn = before, netaddr.HostOwnIP })
}

// publicGateway e um servidor com um certificado em que o sistema confia, como o
// do Pangolin; quem o gere le tudo o que aqui chega.
func publicGateway(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	server := httptest.NewTLSServer(handler)
	t.Cleanup(func() { server.CloseClientConnections(); server.Close() })
	roots := filepath.Join(t.TempDir(), "raizes.pem")
	if err := os.WriteFile(roots, []byte(sealedtest.PEM(server.Certificate().Raw)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSL_CERT_FILE", roots)
	return server
}

func get(w *Ways, p model.Pairing, method string) (string, error) {
	request, _ := http.NewRequest(method, "https://x/a?b=c", nil)
	response, err := w.Carry(p, service, request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return string(body), nil
}

// Na rede local, entre dois nos novos: TLS 1.3, token preso ao certificado desta
// ligacao, o fixo nunca sai, e a ligacao serve a mais de um pedido.
func TestTheLocalNetworkIsSealed(t *testing.T) {
	p := newPeer(t, "192.0.2.7:8531")
	server := p.Edge(t, false, p)
	var opened atomic.Int32
	network(t, map[string]*httptest.Server{"192.0.2.7:443": server})
	dial := reach.Dial
	reach.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		opened.Add(1)
		return dial(ctx, network, address)
	}
	w := &Ways{}
	for range 5 {
		if body, err := get(w, p.pair, "GET"); err != nil || body != "ola" {
			t.Fatal(body, err)
		}
	}
	certificate := signing.ClientCertificate(p.got.Header.Get(signing.HeaderClientCertificate))
	if p.got.TLS.Version != tls.VersionTLS13 || p.got.TLS.DidResume || p.got.Header.Get(signing.HeaderToken) != "" || p.got.Header.Get(headerHost) != service {
		t.Fatal(p.got.TLS.Version, p.got.Header)
	}
	if !signing.HoldsBound(pairID, p.pair.SharedKey, p.got.Header.Get(signing.HeaderBound), certificate) {
		t.Fatal("o token nao e o desta ligacao")
	}
	if got := opened.Load(); got != 2 { // uma prova do endereco e uma ligacao
		t.Fatalf("%d ligacoes para 5 pedidos", got)
	}
}

// Quem responde sem a CA do no, com outro nome, ou so com TLS 1.2, nao recebe nada.
func TestTheWrongServerGetsNothing(t *testing.T) {
	for name, server := range map[string]func(*peer) *httptest.Server{
		"outra CA":   func(p *peer) *httptest.Server { return sealedtest.New(t).Edge(t, false, p) },
		"outro nome": func(p *peer) *httptest.Server { return p.Named(t, service, false, p) },
		"TLS 1.2": func(p *peer) *httptest.Server {
			old := httptest.NewUnstartedServer(p)
			old.TLS = &tls.Config{Certificates: []tls.Certificate{p.Leaf(t, netaddr.DirectDomain)}, MaxVersion: tls.VersionTLS12}
			old.StartTLS()
			t.Cleanup(old.Close)
			return old
		},
	} {
		p := newPeer(t, "192.0.2.7:8531")
		network(t, map[string]*httptest.Server{"192.0.2.7:443": server(p)})
		if _, err := get(&Ways{}, p.pair, "POST"); !errors.Is(err, ErrUnreachable) || p.calls.Load() != 0 {
			t.Errorf("%s: %v, %d pedidos", name, err, p.calls.Load())
		}
	}
	p := newPeer(t, "192.0.2.7:8531")
	network(t, map[string]*httptest.Server{"192.0.2.7:443": p.Edge(t, false, p)})
	p.pair.PeerCA = ""
	if _, err := get(&Ways{}, p.pair, "GET"); !errors.Is(err, ErrUnreachable) || p.calls.Load() != 0 {
		t.Error("sem CA enviou na mesma", err)
	}
}
