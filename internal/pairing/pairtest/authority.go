// Package pairtest e o que os testes do emparelhamento partilham: um servidor que
// atende em claro e por TLS na mesma porta (como o nginx nas duas), um celular e um
// intermediario que troca chaves. So os testes o usam.
package pairtest

import (
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/sealed/sealedtest"
)

// Authority faz uma CA e o certificado do canal direto assinado por ela.
func Authority(t testing.TB) (caPEM string, direct tls.Certificate) {
	t.Helper()
	authority := sealedtest.New(t)
	return authority.PEM, authority.Leaf(t, netaddr.DirectDomain)
}

// Serve atende handler numa porta livre de 127.0.0.1, em claro e por TLS.
func Serve(t testing.TB, direct tls.Certificate, handler http.Handler) *httptest.Server {
	server := httptest.NewUnstartedServer(handler)
	server.Listener = both{server.Listener, &tls.Config{Certificates: []tls.Certificate{direct}}}
	server.Start()
	t.Cleanup(func() { server.CloseClientConnections(); server.Close() })
	return server
}

// Port e a porta de um servidor de Serve.
func Port(server *httptest.Server) string {
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	return port
}

// both aceita as duas coisas na mesma porta: o primeiro byte diz se vem TLS.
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
