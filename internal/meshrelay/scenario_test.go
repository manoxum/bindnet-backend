package meshrelay

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"testing"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"
)

type nodes struct {
	a, b, c *testNode
	ab, bc  string
	seen    http.Header
	path    string
}

func freePort(t *testing.T) string {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	return port
}

// three monta A, B e C com B emparelhado a ambos. C deixa B repartilhar o
// servico; B ainda nao escolheu repassar nada.
func three(t *testing.T, prepare ...func(*nodes)) *nodes {
	t.Helper()
	netaddr.IsHostOwn = func(net.IP) bool { return false }
	t.Cleanup(func() { netaddr.IsHostOwn = netaddr.HostOwnIP })
	n := &nodes{
		a: newNode(t, "BINDNET_TEST_DATABASE_URL_A", "127.0.1.1", fpA, "app.a.bnet.com"),
		b: newNode(t, "BINDNET_TEST_DATABASE_URL_B", "127.0.1.2", fpB, "app.b.bnet.com"),
		c: newNode(t, "BINDNET_TEST_DATABASE_URL_C", "127.0.1.3", fpC, service),
	}
	n.c.origin = func(w http.ResponseWriter, r *http.Request) {
		n.seen, n.path = r.Header.Clone(), r.RequestURI
		w.Write([]byte("ola de C"))
	}
	for _, change := range prepare {
		change(n)
	}
	api, secure := freePort(t), freePort(t)
	for _, node := range []*testNode{n.a, n.b, n.c} {
		node.listen(t, api, secure)
	}
	n.ab = pair(t, n.a, n.b, []string{"app.a.bnet.com"}, []string{"app.b.bnet.com"})
	n.bc = pair(t, n.b, n.c, []string{"app.b.bnet.com"}, []string{service})
	n.offer(t, []string{service})
	n.sync()
	return n
}

// offer muda o que C oferece a B e deixa repartilhar.
func (n *nodes) offer(t *testing.T, reshare []string) {
	t.Helper()
	if _, err := n.c.Actions.UpdateOffer(context.Background(), n.bc, []string{service}, reshare, false, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
}

func (n *nodes) sync() {
	for range 2 {
		for _, node := range []*testNode{n.c, n.b, n.a} {
			node.Reconciler.SyncOnce(context.Background())
		}
	}
}

// repass faz B escolher repassar o servico de C a A.
func (n *nodes) repass(t *testing.T) {
	t.Helper()
	if err := n.b.Relay.Set(context.Background(), n.ab, []pairing.RelayChoice{{Service: service, OwnerFingerprint: fpC}}); err != nil {
		t.Fatal(err)
	}
}

// request faz o pedido do tunel de A a B; change altera-o antes de sair.
func (n *nodes) request(t *testing.T, change ...func(*http.Request)) (*http.Response, error) {
	t.Helper()
	p, err := store.Get(context.Background(), n.a.Node.DB, n.ab)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := http.NewRequest("GET", "https://"+netaddr.DirectDomain+"/a%2Fb//c?x=1", nil)
	r.Header.Set("X-Bindnet-Host", service)
	r.Header.Set(pairing.HeaderRelayTo, fpC)
	mine := n.a.ca.Leaf(t, "A")
	r.Header.Set(pairing.HeaderBound, signing.Bound(p.ID, p.SharedKey, mine.Certificate[0]))
	for _, apply := range change {
		apply(r)
	}
	config := trusting(n.b.ca.PEM)
	config.ServerName, config.Certificates = netaddr.DirectDomain, []tls.Certificate{mine}
	client := &http.Transport{TLSClientConfig: config, DisableCompression: true, DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, n.b.ip+":"+n.b.Node.Ways.SealedPort)
	}}
	t.Cleanup(client.CloseIdleConnections)
	return client.RoundTrip(r)
}

func (n *nodes) status(t *testing.T, change ...func(*http.Request)) int {
	t.Helper()
	response, err := n.request(t, change...)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	return response.StatusCode
}

// within espera por ok e devolve quanto demorou.
func within(t *testing.T, limit time.Duration, what string, ok func() bool) time.Duration {
	t.Helper()
	start := time.Now()
	for !ok() {
		if time.Since(start) > limit {
			t.Fatalf("%s: nao aconteceu em %s", what, limit)
		}
		time.Sleep(5 * time.Millisecond)
	}
	return time.Since(start)
}

// used devolve o caminho que A usa para o servico; "" = nenhum.
func (n *nodes) used(t *testing.T) string {
	t.Helper()
	routes, err := n.a.Relay.Routes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range routes {
		if route.Service == service && route.Unused == "" {
			return route.Via.ID
		}
	}
	return ""
}
