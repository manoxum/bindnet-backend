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
	"bindnet/backend/internal/pairing/sealed/sealedtest"
)

// listen publica o no: a API entre nos, em claro, em api, e o canal direto (TLS)
// em secure.
func (n *testNode) listen(t *testing.T, api, secure string) {
	n.Node.PanelPort, n.Node.Ways.SealedPort = api, secure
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
	peers := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/api/mesh/pairing" + strings.TrimPrefix(r.URL.Path, "/_bindnet/pairing")
		if n.old {
			w = &withoutRelay{ResponseWriter: w, node: n, path: r.URL.Path}
		}
		mux.ServeHTTP(w, r)
	})
	start(api, nil, peers)
	config := &tls.Config{Certificates: []tls.Certificate{n.ca.Leaf(t, netaddr.DirectDomain)}, MinVersion: tls.VersionTLS13, ClientAuth: tls.RequestClientCert}
	start(secure, config, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n.edge(w, r, peers) }))
}

// edge imita o canal direto do nginx: a API entre nos, o repasse e os servicos.
func (n *testNode) edge(w http.ResponseWriter, r *http.Request, peers http.Handler) {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	sealedtest.Tell(r)
	switch {
	case strings.HasPrefix(r.URL.Path, "/_bindnet/pairing/"):
		peers.ServeHTTP(w, r)
		return
	case r.URL.Path == "/_bindnet/sealed":
		w.WriteHeader(map[bool]int{true: http.StatusNotFound, false: http.StatusNoContent}[n.old])
		return
	case r.Header.Get(pairing.HeaderRelayTo) != "":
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
	ask.Header.Set("X-Original-Host", r.Header.Get("X-Bindnet-Host"))
	ask.Header.Set("X-Original-IP", ip)
	ask.Header.Set("X-Bindnet-Via-Gateway", "1")
	ask.Header.Set("X-Bindnet-Entrance", "direct")
	if !n.Gate.Authorize(r.Context(), ask) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	n.origin(w, r)
}
