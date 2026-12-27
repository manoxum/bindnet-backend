package sealed_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/sealed"
	"bindnet/backend/internal/pairing/sealed/sealedtest"
)

// Muitos pedidos ao mesmo tempo nao abrem ligacoes sem fim, e os WebSockets abertos,
// por muitos que sejam, nao tiram o lugar aos pedidos.
func TestLinksAreLimitedButSocketsDoNotBlockRequests(t *testing.T) {
	authority := sealedtest.New(t)
	release := make(chan struct{})
	server := authority.Edge(t, false, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ws":
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				return
			}
			_, _ = io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
		case "/espera":
			<-release
		}
	}))
	p := model.Pairing{ID: "11111111-2222-4333-8444-555555555555", SharedKey: strings.Repeat("ab", 32), PeerCA: authority.PEM}
	var opened atomic.Int32
	var lines sealed.Lines
	line, err := lines.To(p, "lan", func(ctx context.Context) (net.Conn, error) {
		opened.Add(1)
		return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
	})
	if err != nil {
		t.Fatal(err)
	}
	ask := func(path string) (*http.Response, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		t.Cleanup(cancel)
		request, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://x"+path, nil)
		if path == "/ws" {
			request.Header.Set("Connection", "Upgrade")
			request.Header.Set("Upgrade", "websocket")
		}
		return line.RoundTrip(request)
	}
	for range 40 {
		response, err := ask("/ws")
		if err != nil || response.StatusCode != http.StatusSwitchingProtocols {
			t.Fatal(err)
		}
		t.Cleanup(func() { response.Body.Close() })
	}
	opened.Store(0)
	var all sync.WaitGroup
	for range 60 {
		all.Go(func() {
			response, err := ask("/espera")
			if err != nil {
				t.Error(err)
				return
			}
			response.Body.Close()
		})
	}
	time.Sleep(time.Second)
	got := opened.Load()
	close(release)
	all.Wait()
	if got != 32 {
		t.Fatalf("%d ligacoes para 60 pedidos", got)
	}
}
