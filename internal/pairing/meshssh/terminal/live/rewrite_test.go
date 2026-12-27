package live_test

import (
	"bufio"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing/meshssh/gateway"
)

// rewrite poe alguem no meio do canal direto, a mudar a resposta que abre a
// ligacao SSH (o canal e HTTP).
func (b *bindnet) rewrite(_ *testing.T, change func(answer string) string) {
	b.filter = func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(meddler{ResponseWriter: w, change: change}, r)
		})
	}
}

type meddler struct {
	http.ResponseWriter
	change func(string) string
}

func (m meddler) Unwrap() http.ResponseWriter { return m.ResponseWriter }

func (m meddler) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, buffered, err := http.NewResponseController(m.ResponseWriter).Hijack()
	return &meddledConn{Conn: conn, change: m.change}, buffered, err
}

type meddledConn struct {
	net.Conn
	change func(string) string
	head   strings.Builder
	passed bool
}

func (c *meddledConn) Write(p []byte) (int, error) {
	if c.passed {
		return c.Conn.Write(p)
	}
	c.head.Write(p)
	if strings.HasSuffix(c.head.String(), "\r\n\r\n") {
		c.passed = true
		if _, err := c.Conn.Write([]byte(c.change(c.head.String()))); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

func dropHeader(answer, prefix string) string {
	var kept []string
	for line := range strings.SplitSeq(answer, "\r\n") {
		if !strings.HasPrefix(line, prefix) {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\r\n")
}

// fingerprintable devolve "tipo base64" da chave publica.
func fingerprintable(t *testing.T, pem string) string {
	t.Helper()
	line, err := gateway.AuthorizedKeyLine(pem)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(line)[:2], " ")
}

func port(s *httptest.Server) string {
	_, p, _ := net.SplitHostPort(strings.TrimPrefix(s.URL, "http://"))
	return p
}
