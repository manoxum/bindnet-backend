package edge

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bindnet/backend/internal/meshlive"
	"bindnet/backend/internal/pairing"
)

// owner faz de emparelhamentos de C para as ligacoes que ficam abertas.
type owner struct {
	withdrawn atomic.Bool
	mu        sync.Mutex
	asked     http.Header
}

func (o *owner) Admit(_ context.Context, r *http.Request) (pairing.Held, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.asked = r.Header.Clone()
	return pairing.Held{ID: idBC, Host: r.Header.Get("X-Original-Host")}, holds(r, idBC) && !o.withdrawn.Load()
}

func (o *owner) Holds(context.Context, pairing.Held) (bool, error) { return !o.withdrawn.Load(), nil }

// asC monta a parte de C que as segue, a frente de next.
func asC(t *testing.T, next http.Handler) (*owner, http.Handler) {
	edge := meshlive.Edge
	meshlive.Edge = ipC + ":443"
	t.Cleanup(func() { meshlive.Edge = edge })
	o := &owner{}
	live := meshlive.New(o)
	go live.Run(t.Context(), time.Second)
	return o, live.Wrap(next)
}

// O dono retira o servico: um WebSocket de quem lho pede diretamente, aberto na rede
// local, cai em menos de dois segundos. O nginx sozinho deixava-o aberto.
func TestEdgeOwnerCutsOpenSocket(t *testing.T) {
	r := start(t)
	conn := r.socket(t, direct)
	pings(t, conn, 10)
	r.owner.mu.Lock()
	asked := r.owner.asked
	r.owner.mu.Unlock()
	if asked.Get("X-Bindnet-Entrance") != "direct" || asked.Get("X-Original-IP") == "" || asked.Get("X-Original-Port") == "" || asked.Get("X-Bindnet-TLS-Name") != pairing.DirectDomain {
		t.Errorf("C foi perguntado com %v", asked)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	cut := time.Now()
	r.owner.withdrawn.Store(true)
	if _, err := conn.Read(make([]byte, 1)); err != io.EOF {
		t.Fatal("a ligacao continuou aberta", err)
	}
	t.Logf("cortada em %s", time.Since(cut))
	if response, _ := r.get(t, r.client, "GET", "https://"+direct+"/_bindnet_open/x", nil); response.StatusCode != 404 && r.path != "/_bindnet_open/x" {
		t.Errorf("a porta interna abriu de fora: %d %s", response.StatusCode, r.path)
	}
}

// Um fio de outro no so chega ao canal direto: peca o nome que pedir, no TLS ou por dentro,
// um projeto que so se abre na rede local fica fora do alcance dele.
func TestEdgeTunnelsReachOnlyTheDirectChannel(t *testing.T) {
	start(t)
	for _, c := range []struct {
		port, name, host string
		opens            bool
	}{{"443", project, project, true}, {"8534", project, project, false}, {"8534", pairing.DirectDomain, project, false}} {
		client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true, ServerName: c.name}, DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, ipC+":"+c.port)
		}}}
		request, _ := http.NewRequest("GET", "https://"+c.host+"/", nil)
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if opened := strings.Contains(string(body), "ensaio"); opened != c.opens || !c.opens && response.StatusCode < 400 {
			t.Errorf("porta %s, TLS %s, Host %s: %d, chegou ao projeto: %v", c.port, c.name, c.host, response.StatusCode, opened)
		}
	}
}
