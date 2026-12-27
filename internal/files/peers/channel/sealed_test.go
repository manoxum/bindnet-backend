package channel

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/reach"
	"bindnet/backend/internal/pairing/sealed/sealedtest"
)

// node e o canal direto do outro no; seen e o que lhe chegou.
type node struct {
	server  *httptest.Server
	seen    []string
	channel *Channel
	pairing pairing.Pairing
}

func newNode(t testing.TB, name string, handler http.HandlerFunc) *node {
	n, authority := &node{}, sealedtest.New(t)
	if handler == nil {
		handler = func(_ http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			n.seen = append(n.seen, r.Host+" "+r.URL.Path)
		}
	}
	n.server = authority.Named(t, name, false, handler)
	netaddr.IsHostOwn = func(net.IP) bool { return false } // os dois nos correm aqui
	probe := reach.Dial
	reach.Dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, n.server.Listener.Addr().String())
	}
	t.Cleanup(func() { netaddr.IsHostOwn, reach.Dial = netaddr.HostOwnIP, probe })
	n.channel = New(nil, pairing.NewService(nil, "", nil))
	n.pairing = pairing.Pairing{ID: "11111111-2222-4333-8444-555555555555", SharedKey: strings.Repeat("ab", 32), Channels: []string{"192.0.2.1:8531"}, PeerCA: authority.PEM}
	return n
}

// filler e conteudo que nao custa a produzir: mede-se o canal, nao a origem.
type filler struct{}

func (filler) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(i)
	}
	return len(p), nil
}

func (n *node) put(pr pairing.Pairing, size int) error {
	open := func() (io.Reader, int64, error) { return io.LimitReader(filler{}, int64(size)), int64(size), nil }
	resp, err := n.channel.PeerRequest(context.Background(), pr, http.MethodPut, "/"+pr.ID+"/files/inbox", nil, nil, open)
	if err == nil {
		resp.Body.Close()
	}
	return err
}

// O conteudo so vai por TLS e so para quem tem um certificado da CA do no; sem
// ela, ou com outra, nao vai: nunca volta ao canal em claro.
func TestContentOnlyGoesToTheHolderOfThePeerCA(t *testing.T) {
	n := newNode(t, pairing.DirectDomain, nil)
	if err := n.put(n.pairing, 1024); err != nil || len(n.seen) != 1 || n.seen[0] != pairing.DirectDomain+" /_bindnet/pairing/"+n.pairing.ID+"/files/inbox" {
		t.Fatalf("devia ter ido por TLS: %v %q", err, n.seen)
	}
	for name, ca := range map[string]string{"outra CA": sealedtest.New(t).PEM, "sem CA": ""} {
		forged := n.pairing
		forged.PeerCA = ca
		if err := n.put(forged, 1024); err == nil || len(n.seen) != 1 {
			t.Fatalf("%s: enviou na mesma: %v %q", name, err, n.seen)
		}
	}
	wrong := newNode(t, "loja.a.bnet.com", nil)
	if err := wrong.put(wrong.pairing, 1024); err == nil || len(wrong.seen) != 0 {
		t.Fatalf("aceitou um certificado de outro nome: %v %q", err, wrong.seen)
	}
}

// Debito do envio no mesmo computador (go test -bench Sealed).
func BenchmarkSealedUpload(b *testing.B) {
	const size = 64 << 20
	n := newNode(b, pairing.DirectDomain, nil)
	b.SetBytes(size)
	for b.Loop() {
		if err := n.put(n.pairing, size); err != nil {
			b.Fatal(err)
		}
	}
}
