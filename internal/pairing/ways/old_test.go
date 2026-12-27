package ways

import (
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/signing"
)

// Um no antigo continua servido na rede local, por TLS conferido, no site do
// servico e com o token que conhece.
func TestAnOldNodeIsStillServedOnTheLocalNetwork(t *testing.T) {
	p := newPeer(t, "192.0.2.7:8531")
	server := httptest.NewUnstartedServer(p)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{p.Leaf(t, netaddr.DirectDomain, service)}}
	server.StartTLS()
	t.Cleanup(server.Close)
	network(t, map[string]*httptest.Server{"192.0.2.7:443": server})
	if body, err := get(&Ways{}, p.pair, "GET"); err != nil || body != "ola" {
		t.Fatal(body, err)
	}
	if p.got.Header.Get(signing.HeaderToken) != signing.Token(pairID, p.pair.SharedKey) || p.got.Header.Get(signing.HeaderBound) != "" || p.got.Host != service {
		t.Fatal(p.got.Host, p.got.Header)
	}
}

// Pelo gateway nunca se desce em silencio: a um no antigo o pedido nao segue, e
// a quem ja mostrou ser novo um 404 do servidor nao o faz passar por antigo.
func TestTheGatewayNeverDowngrades(t *testing.T) {
	var asked []*http.Request
	server := publicGateway(t, func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r)
		http.NotFound(w, r)
	})
	p := newPeer(t, "https://example.com")
	network(t, map[string]*httptest.Server{"example.com:443": server})
	w := &Ways{}
	if _, err := get(w, p.pair, "GET"); !errors.Is(err, ErrOld) {
		t.Fatal(err)
	}
	w.Lines.Proved(pairID)
	if _, err := get(w, p.pair, "GET"); err == nil || errors.Is(err, ErrOld) {
		t.Fatal(err)
	}
	if len(asked) != 2 {
		t.Fatalf("%d pedidos", len(asked))
	}
	for _, r := range asked {
		if !strings.HasSuffix(r.URL.Path, "/"+pairID+"/sealed") || r.Header.Get(signing.HeaderToken)+r.Header.Get(signing.HeaderBound)+r.Header.Get(headerHost) != "" {
			t.Errorf("o servidor do gateway viu %s %v", r.URL, r.Header)
		}
	}
}

// Um servidor no meio do gateway abre o fio e tenta fazer de outro no: sem a CA
// dele o TLS de dentro nao fecha, e nada do pedido sai.
func TestTheGatewayServerCannotPoseAsThePeer(t *testing.T) {
	p := newPeer(t, "https://example.com")
	server := publicGateway(t, func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: bindnet-sealed\r\n\r\n"))
		first := make([]byte, 4096)
		n, _ := conn.Read(first)
		if strings.Contains(string(first[:n]), service) || strings.Contains(string(first[:n]), "HTTP/1.1") {
			t.Error("o pedido saiu antes de se saber quem responde")
		}
	})
	network(t, map[string]*httptest.Server{"example.com:443": server})
	if _, err := get(&Ways{}, p.pair, "POST"); !errors.Is(err, ErrUnreachable) {
		t.Fatal(err)
	}
}
