package meshlive

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/ways"
)

type consent struct {
	withdrawn, silent atomic.Bool
	asked             atomic.Int32
}

func (c *consent) Admit(_ context.Context, r *http.Request) (pairing.Held, bool) {
	return pairing.Held{ID: r.Header.Get("X-Bindnet-Bound"), Host: r.Header.Get("X-Original-Host")}, !c.withdrawn.Load()
}

func (c *consent) Holds(context.Context, pairing.Held) (bool, error) {
	c.asked.Add(1)
	if c.silent.Load() {
		return false, errors.New("a base nao respondeu")
	}
	return !c.withdrawn.Load(), nil
}

// start poe um servico atras do nginx deste no e o backend a frente dele.
func start(t *testing.T) (*consent, *Live, string, *http.Header) {
	var seen http.Header
	nginx := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Clone()
		seen.Set("Pedido", r.Host+" "+r.RequestURI)
		if r.Header.Get("Upgrade") == "" {
			_, _ = io.WriteString(w, "data: ola\n\n")
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		conn, buffer, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
		_, _ = io.Copy(conn, buffer)
	}))
	edge := ways.Edge
	ways.Edge = nginx.Listener.Addr().String()
	c := &consent{}
	live := New(c)
	backend := httptest.NewServer(live.Wrap(http.NotFoundHandler()))
	t.Cleanup(func() { backend.Close(); nginx.CloseClientConnections(); nginx.Close(); ways.Edge = edge })
	return c, live, backend.Listener.Addr().String(), &seen
}

func open(t *testing.T, address, extra string) (net.Conn, *bufio.Reader, string) {
	t.Helper()
	conn, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	_, _ = io.WriteString(conn, "GET /_bindnet_open/a%2Fb//c?x=1 HTTP/1.1\r\nHost: backend\r\nX-Original-Host: app.eu.bnet.com\r\nX-Bindnet-Origin: https://x\r\nX-Forwarded-For: 192.0.2.7\r\n"+extra+"\r\n")
	reader := bufio.NewReader(conn)
	status, err := reader.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	return conn, reader, strings.TrimSpace(status)
}

const (
	token  = "X-Bindnet-Bound: par\r\n"
	socket = token + "Connection: Upgrade\r\nUpgrade: websocket\r\n"
	events = token + "Accept: text/event-stream\r\n"
)

// Uma ligacao aberta cai em menos de dois segundos depois de o acesso acabar, mesmo
// que ninguem avise, e nunca por a base deixar de responder.
func TestAnOpenLinkIsCut(t *testing.T) {
	for name, kind := range map[string]string{"WebSocket": socket, "eventos": events} {
		c, live, address, seen := start(t)
		_, reader, status := open(t, address, kind)
		if !strings.Contains(status, " 101 ") && !strings.Contains(status, " 200 ") {
			t.Fatal(name, status)
		}
		if got := seen.Get("Pedido"); got != "app.eu.bnet.com /a%2Fb//c?x=1" || seen.Get("X-Bindnet-Bound") != "" || seen.Get("X-Forwarded-For") != "192.0.2.7" {
			t.Errorf("%s: chegou ao servico %v", name, *seen)
		}
		ended := make(chan struct{})
		go func() { _, _ = io.Copy(io.Discard, reader); close(ended) }()
		go live.Run(t.Context(), time.Second)
		c.silent.Store(true)
		select {
		case <-ended:
			t.Fatal(name, "caiu sem razao")
		case <-time.After(1500 * time.Millisecond):
		}
		c.silent.Store(false)
		c.withdrawn.Store(true)
		select {
		case <-ended:
		case <-time.After(2 * time.Second):
			t.Fatal(name, "continuou aberto depois de o acesso acabar")
		}
		asked := c.asked.Load()
		if time.Sleep(1200 * time.Millisecond); c.asked.Load() != asked {
			t.Error(name, "continua a perguntar sem ligacoes abertas")
		}
	}
}

func TestOnlyAPairedNodeEnters(t *testing.T) {
	c, _, address, _ := start(t)
	if _, _, status := open(t, address, "Upgrade: websocket\r\n"); !strings.Contains(status, " 403 ") {
		t.Error("sem emparelhamento:", status)
	}
	c.withdrawn.Store(true)
	if _, _, status := open(t, address, socket); !strings.Contains(status, " 403 ") {
		t.Error("recusado:", status)
	}
}
