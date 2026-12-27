package channel

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/reach"
)

// localCA devolve uma CA (PEM) e um certificado dela para name.
func localCA(t testing.TB, name string) (string, tls.Certificate) {
	t.Helper()
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "CA de ensaio"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name}, NotBefore: ca.NotBefore, NotAfter: ca.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, leaf, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})), tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// node e o nginx do outro no: a porta em claro e a porta TLS do canal direto.
type node struct {
	plain, sealed *httptest.Server
	seen          []string
	ca            string
	channel       *Channel
	pairing       pairing.Pairing
}

func newNode(t testing.TB, name string) *node {
	n := &node{}
	handler := func(how string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			n.seen = append(n.seen, how+" "+r.Host+" "+r.URL.Path)
		})
	}
	var certificate tls.Certificate
	n.ca, certificate = localCA(t, name)
	n.plain, n.sealed = httptest.NewServer(handler("claro")), httptest.NewUnstartedServer(handler("tls"))
	n.sealed.TLS = &tls.Config{Certificates: []tls.Certificate{certificate}}
	n.sealed.StartTLS()
	t.Cleanup(func() { n.plain.Close(); n.sealed.Close() })
	// O canal em claro e sempre a porta 80: liga-se ao servidor de teste.
	netaddr.IsHostOwn = func(net.IP) bool { return false } // os dois nos correm aqui
	real := HTTPClient
	HTTPClient = &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, n.plain.Listener.Addr().String())
	}}}
	probe := reach.Dial
	reach.Dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, n.plain.Listener.Addr().String())
	}
	_, TLSPort, _ = net.SplitHostPort(n.sealed.Listener.Addr().String())
	t.Cleanup(func() { TLSPort, HTTPClient, netaddr.IsHostOwn, reach.Dial = "443", real, netaddr.HostOwnIP, probe })
	n.channel = New(nil, pairing.NewService(nil, "", nil))
	n.pairing = pairing.Pairing{ID: "11111111-2222-4333-8444-555555555555", SharedKey: strings.Repeat("ab", 32), Channels: []string{"127.0.0.1:8531"}, PeerCA: n.ca}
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

// Com a CA do outro no guardada, o conteudo so vai por TLS e so para quem tem um
// certificado dessa CA; nunca volta ao canal em claro.
func TestContentGoesSealedWhenThePeerCAIsKnown(t *testing.T) {
	n := newNode(t, pairing.DirectDomain)
	if err := n.put(n.pairing, 1024); err != nil || len(n.seen) != 1 || n.seen[0] != "tls "+pairing.DirectDomain+" /_bindnet/pairing/"+n.pairing.ID+"/files/inbox" {
		t.Fatalf("devia ter ido por TLS: %v %q", err, n.seen)
	}
	// Outra CA (alguem a responder pelo no) ou outro nome no certificado: nao vai.
	other, _ := localCA(t, pairing.DirectDomain)
	forged := n.pairing
	forged.PeerCA = other
	if err := n.put(forged, 1024); err == nil || len(n.seen) != 1 {
		t.Fatalf("aceitou quem nao tem a CA do no, ou voltou ao claro: %v %q", err, n.seen)
	}
	// Emparelhamento antigo, sem CA guardada: como antes.
	old := n.pairing
	old.PeerCA = ""
	if err := n.put(old, 1024); err != nil || len(n.seen) != 2 || !strings.HasPrefix(n.seen[1], "claro "+pairing.DirectDomain) {
		t.Fatalf("sem CA devia ir como antes: %v %q", err, n.seen)
	}
	wrong := newNode(t, "loja.a.bnet.com")
	if err := wrong.put(wrong.pairing, 1024); err == nil || len(wrong.seen) != 0 {
		t.Fatalf("aceitou um certificado de outro nome: %v %q", err, wrong.seen)
	}
}

// Debito do envio no mesmo computador, em claro e por TLS (go test -bench Sealed).
func BenchmarkSealedUpload(b *testing.B) {
	const size = 64 << 20
	for _, how := range []string{"claro", "tls"} {
		b.Run(how, func(b *testing.B) {
			n := newNode(b, pairing.DirectDomain)
			if how == "claro" {
				n.pairing.PeerCA = ""
			}
			b.SetBytes(size)
			for b.Loop() {
				if err := n.put(n.pairing, size); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
