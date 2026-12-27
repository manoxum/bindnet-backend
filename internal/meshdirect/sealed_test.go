package meshdirect

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/sealed"
	"bindnet/backend/internal/pairing/ways"
)

// listening guarda tudo o que passa pelo servidor do gateway.
type listening struct {
	net.Conn
	mu   *sync.Mutex
	seen *bytes.Buffer
}

func (l listening) Read(p []byte) (int, error) {
	n, err := l.Conn.Read(p)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seen.Write(p[:n])
	return n, err
}

func (l listening) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seen.Write(p)
	return l.Conn.Write(p)
}

// O servidor do gateway ve um fio de bytes: nem o pedido, nem a resposta, nem o
// token. O no sabe que veio do gateway, e o fio cai com a revogacao.
func TestTheGatewayServerReadsNothing(t *testing.T) {
	var r *rig
	fromGateway := false
	r = start(t, func(w http.ResponseWriter, request *http.Request) {
		address, port, _ := net.SplitHostPort(request.RemoteAddr)
		fromGateway = r.known.tunnels.Has(address, port) && !r.known.tunnels.Has("192.0.2.7", port)
		_, _ = io.Copy(w, request.Body)
		_, _ = io.WriteString(w, " resposta-secreta")
	})
	r.known.granted.Store([]string{"app", "loja"})
	edge := ways.Edge
	ways.Edge = r.far.Listener.Addr().String()
	defer func() { ways.Edge = edge }()
	mux := http.NewServeMux()
	r.RegisterRoutes(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	var mu sync.Mutex
	var seen bytes.Buffer
	// open faz de gateway: leva a mudanca de protocolo e depois so bytes.
	open := func(signature string) (net.Conn, int) {
		conn, err := net.Dial("tcp", server.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(conn, "GET /api/mesh/pairing/"+pairID+sealed.Suffix+" HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: "+sealed.Upgrade+"\r\n"+pairing.HeaderSignature+": "+signature+"\r\n\r\n")
		head := make([]byte, 0, 256)
		for one := make([]byte, 1); !bytes.HasSuffix(head, []byte("\r\n\r\n")); head = append(head, one[0]) {
			if _, err := io.ReadFull(conn, one); err != nil {
				t.Fatal(err)
			}
		}
		if !strings.HasPrefix(string(head), "HTTP/1.1 101") {
			conn.Close()
			return nil, http.StatusUnauthorized
		}
		return listening{conn, &mu, &seen}, http.StatusSwitchingProtocols
	}
	if _, status := open("ma"); status != http.StatusUnauthorized {
		t.Fatal("abriu a quem nao assina", status)
	}
	var raw net.Conn
	var lines sealed.Lines
	line, err := lines.To(r.known.pair, "gateway", func(context.Context) (net.Conn, error) { raw, _ = open("boa"); return raw, nil })
	if err != nil {
		t.Fatal(err)
	}
	request, _ := http.NewRequest("POST", "https://"+pairing.DirectDomain+"/caminho-secreto", strings.NewReader("pedido-secreto"))
	response, err := line.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if string(body) != "pedido-secreto resposta-secreta" || !fromGateway {
		t.Fatalf("%q; contado como gateway: %v", body, fromGateway)
	}
	mu.Lock()
	for _, secret := range []string{"secret", pairID + ".", "X-Bindnet", "HTTP/1.1", "aabb"} {
		if bytes.Contains(seen.Bytes(), []byte(secret)) {
			t.Errorf("o servidor do gateway leu %q", secret)
		}
	}
	mu.Unlock()

	// Um servico novo nao mexe no fio; retirar um fecha-o, e o seguinte abre sem ele.
	raw, _ = open("boa")
	r.known.granted.Store([]string{"app", "loja", "nova"})
	r.known.tunnels.Recheck()
	if stays(raw, 2*time.Second) != nil {
		t.Fatal("o fio caiu sem se retirar nada")
	}
	r.known.granted.Store([]string{"app", "nova"})
	if stays(raw, 2*time.Second) == nil {
		t.Fatal("o fio continuou aberto depois de se retirar um servico")
	}
	raw, _ = open("boa")
	if stays(raw, 2*time.Second) != nil {
		t.Fatal("o fio novo nao ficou aberto")
	}
	r.known.revoked.Store(true)
	r.known.tunnels.Recheck()
	if stays(raw, 2*time.Second) == nil {
		t.Fatal("o fio continuou aberto depois da revogacao")
	}
}

// stays le ate o fio fechar; nil se continuar aberto.
func stays(raw net.Conn, limit time.Duration) error {
	_ = raw.(listening).Conn.SetReadDeadline(time.Now().Add(limit))
	for {
		_, err := raw.Read(make([]byte, 1024))
		if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
