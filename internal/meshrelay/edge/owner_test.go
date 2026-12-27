package edge

import (
	"context"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"bindnet/backend/internal/meshlive"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/ways"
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
	edge := ways.Edge
	ways.Edge = ipC + ":443"
	t.Cleanup(func() { ways.Edge = edge })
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
