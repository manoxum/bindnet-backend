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
)

// listen publica o no: a API entre nos em api e os servicos (TLS) em secure.
func (n *testNode) listen(t *testing.T, api, secure string) {
	n.Node.PanelPort, n.relay.routes.port = api, secure
	mux := http.NewServeMux()
	n.RegisterPeerRoutes(mux)
	start := func(port string, config *tls.Config, handler http.Handler) {
		listener, err := net.Listen("tcp", n.ip+":"+port)
		if err != nil {
			t.Fatal(err)
		}
		if config != nil {
			listener = tls.NewListener(listener, config)
		}
		server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: handler}}
		server.Start()
		t.Cleanup(func() { server.CloseClientConnections(); server.Close() })
	}
	start(api, nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/api/mesh/pairing" + strings.TrimPrefix(r.URL.Path, "/_bindnet/pairing")
		if n.old {
			w = &withoutRelay{ResponseWriter: w, node: n, path: r.URL.Path}
		}
		mux.ServeHTTP(w, r)
	}))
	start(secure, &tls.Config{Certificates: []tls.Certificate{n.leaf(netaddr.DirectDomain, "*.c.bnet.com", "*.b.bnet.com", "*.a.bnet.com")}}, http.HandlerFunc(n.edge))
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
