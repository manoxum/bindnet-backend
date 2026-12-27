// Package pairtest e o que os testes do emparelhamento partilham: uma CA, um
// servidor que atende em claro e por TLS na mesma porta (como o nginx nas duas), um
// celular e um intermediario que troca chaves. So os testes o usam.
package pairtest

import (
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
	"sync"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/netaddr"
)

// Authority faz uma CA e o certificado do canal direto assinado por ela.
func Authority(t testing.TB) (caPEM string, direct tls.Certificate) {
	t.Helper()
	issue := func(template, parent *x509.Certificate, public *ecdsa.PublicKey, signer *ecdsa.PrivateKey) []byte {
		template.NotBefore, template.NotAfter = time.Now().Add(-time.Minute), time.Now().Add(time.Hour)
		der, err := x509.CreateCertificate(rand.Reader, template, parent, public, signer)
		if err != nil {
			t.Fatal(err)
		}
		return der
	}
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "teste"}, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	root := issue(ca, ca, &caKey.PublicKey, caKey)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	leaf := issue(&x509.Certificate{SerialNumber: big.NewInt(2), DNSNames: []string{netaddr.DirectDomain}}, ca, &key.PublicKey, caKey)
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: root})), tls.Certificate{Certificate: [][]byte{leaf}, PrivateKey: key}
}

// Serve atende handler numa porta livre de 127.0.0.1, em claro e por TLS.
func Serve(t testing.TB, direct tls.Certificate, handler http.Handler) *httptest.Server {
	server := httptest.NewUnstartedServer(handler)
	server.Listener = Both(server.Listener, direct)
	server.Start()
	t.Cleanup(func() { server.CloseClientConnections(); server.Close() })
	return server
}

// Port e a porta de um servidor de Serve.
func Port(server *httptest.Server) string {
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	return port
}

// Both aceita as duas coisas na mesma porta: o primeiro byte diz se vem TLS.
func Both(listener net.Listener, direct tls.Certificate) net.Listener {
	return both{listener, &tls.Config{Certificates: []tls.Certificate{direct}}}
}

type both struct {
	net.Listener
	config *tls.Config
}

func (b both) Accept() (net.Conn, error) {
	conn, err := b.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &either{Conn: conn, config: b.config}, nil
}

type either struct {
	net.Conn
	config *tls.Config
	once   sync.Once
	inside net.Conn
}

func (e *either) open() net.Conn {
	e.once.Do(func() {
		first := make([]byte, 1)
		n, _ := io.ReadFull(e.Conn, first)
		e.inside = &prefixed{Conn: e.Conn, first: first[:n]}
		if n == 1 && first[0] == 0x16 { // registo TLS de aperto de mao
			e.inside = tls.Server(e.inside, e.config)
		}
	})
	return e.inside
}

func (e *either) Read(p []byte) (int, error)  { return e.open().Read(p) }
func (e *either) Write(p []byte) (int, error) { return e.open().Write(p) }

type prefixed struct {
	net.Conn
	first []byte
}

func (c *prefixed) Read(p []byte) (int, error) {
	if len(c.first) > 0 && len(p) > 0 {
		n := copy(p, c.first)
		c.first = c.first[n:]
		return n, nil
	}
	return c.Conn.Read(p)
}

// Forward leva os bytes de address a target sem os abrir, como outro IP do mesmo
// computador.
func Forward(t testing.TB, address, target string) {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Skipf("sem %s: %v", address, err)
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
