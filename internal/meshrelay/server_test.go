package meshrelay

import (
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/pairtest"
)

// listen publica o no: a API entre nos em api (em claro e por TLS) e os servicos (TLS) em secure.
func (n *testNode) listen(t *testing.T, api, secure string) {
	n.Node.PanelPort, n.relay.routes.port = api, secure
	mux := http.NewServeMux()
	n.RegisterPeerRoutes(mux)
	certificate := n.leaf(netaddr.DirectDomain, "*.c.bnet.com", "*.b.bnet.com", "*.a.bnet.com")
	start := func(port string, wrap func(net.Listener) net.Listener, handler http.Handler) {
		listener, err := net.Listen("tcp", n.ip+":"+port)
		if err != nil {
			t.Fatal(err)
		}
		listener = wrap(listener)
		server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: handler}}
		server.Start()
		t.Cleanup(func() { server.CloseClientConnections(); server.Close() })
	}
	// Como as portas 80 e 443 do nginx: o pedido em claro, e o resto por TLS.
	both := func(l net.Listener) net.Listener { return pairtest.Both(l, certificate) }
	only := func(l net.Listener) net.Listener {
		return tls.NewListener(l, &tls.Config{Certificates: []tls.Certificate{certificate}})
	}
	start(api, both, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/api/mesh/pairing" + strings.TrimPrefix(r.URL.Path, "/_bindnet/pairing")
		if n.old {
			w = &withoutRelay{ResponseWriter: w, node: n, request: r}
		}
		mux.ServeHTTP(w, r)
	}))
	start(secure, only, http.HandlerFunc(n.edge))
}

// edge imita os sites do nginx: entrada direta (repasse) e site exposto.
func (n *testNode) edge(w http.ResponseWriter, r *http.Request) {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if r.Host == netaddr.DirectDomain && r.Header.Get(pairing.HeaderRelayTo) != "" {
		if n.old {
			w.WriteHeader(http.StatusMisdirectedRequest)
			return
		}
		r.Header.Set("X-Bindnet-Entrance", "direct")
		r.Header.Set("X-Original-IP", ip)
		r.RequestURI = "/_bindnet_relay" + r.RequestURI
		n.relay.Wrap(http.NotFoundHandler()).ServeHTTP(w, r)
		return
	}
	ask := httptest.NewRequest("GET", "/", nil)
	ask.Header = r.Header.Clone()
	ask.Header.Set("X-Original-Host", r.Host)
	ask.Header.Set("X-Original-IP", ip)
	if !n.Gate.Authorize(r.Context(), ask) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	n.origin(w, r)
}
