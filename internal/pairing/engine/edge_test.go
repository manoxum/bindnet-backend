package engine

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/sealed/sealedtest"
	"bindnet/backend/internal/pairing/signing"
)

// secure e a porta TLS de cada no, pela porta em claro.
var secure = map[*httptest.Server]*httptest.Server{}

// facing diz a s onde esta o outro no.
func facing(s *Engine, other *httptest.Server) {
	s.Node.PanelPort = port(other)
	_, s.Node.Ways.SealedPort, _ = net.SplitHostPort(secure[other].Listener.Addr().String())
}

// boundTo e o pedido do no p, com o token preso a uma ligacao.
func boundTo(t *testing.T, p model.Pairing) http.Header {
	header := http.Header{}
	sealedtest.Show(header, p.ID, p.SharedKey, sealedtest.New(t).Leaf(t, "outro no").Certificate[0])
	return header
}

func authorizeAs(s *Engine, token, host, ip string) bool {
	return authorizeWith(s, http.Header{http.CanonicalHeaderKey(signing.HeaderToken): {token}}, host, ip)
}

func authorizeWith(s *Engine, shown http.Header, host, ip string) bool {
	r := httptest.NewRequest("GET", "/api/mesh/pairing/authorize", nil)
	r.Header = shown.Clone()
	r.Header.Set("X-Original-Host", host)
	r.Header.Set("X-Original-IP", ip)
	return s.Gate.Authorize(context.Background(), r)
}

// forward leva a target o que chegar a outro endereco.
func forward(t *testing.T, ip, port, target string) {
	listener, err := net.Listen("tcp", ip+":"+port)
	if err != nil {
		t.Skipf("sem %s: %v", ip, err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			from, err := listener.Accept()
			if err != nil {
				return
			}
			to, err := net.Dial("tcp", target)
			if err != nil {
				from.Close()
				continue
			}
			go func() { _, _ = io.Copy(to, from); to.Close() }()
			go func() { _, _ = io.Copy(from, to); from.Close() }()
		}
	}()
}
