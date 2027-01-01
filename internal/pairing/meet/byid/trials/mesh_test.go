package trials

import (
	"context"
	"io"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/path"
	"bindnet/backend/internal/pairing/punch"
)

// meshed faz da procura de a um caminho pela malha ate b, sem nada na rede publica.
func meshed(a, b *node) {
	a.Via = func(ctx context.Context, id string, own netip.AddrPort) (io.ReadWriteCloser, netip.AddrPort, bool, error) {
		_, at, _ := b.Punch(ctx)
		near, far := net.Pipe()
		go b.Called(far, own)
		return near, at, true, nil
	}
}

// TestMeshWaitMeasured mede, com os tempos verdadeiros, quanto se espera pela malha quando os dois NAT
// nao se deixam furar: BINDNET_MEDIR=1 go test -run TestMeshWaitMeasured.
func TestMeshWaitMeasured(t *testing.T) {
	if os.Getenv("BINDNET_MEDIR") == "" {
		t.Skip("só a pedido: BINDNET_MEDIR")
	}
	for range 3 {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			w := newWorld()
			a, b := w.node(t, rui, mobile), w.node(t, ana, other)
			for _, n := range []*node{a, b} {
				n.WatchEach = 0 // os de sempre
			}
			b.Sync(t.Context(), true)
			meshed(a, b)
			log, from := path.New(), time.Now()
			met, err := a.Find(path.With(t.Context(), log), bindnetid.Of(ana), quiet)
			if err != nil || !met.Conn.Relayed() {
				t.Fatal(met, err)
			}
			t.Logf("pela malha em %.1f s", time.Since(from).Seconds())
		})
	}
}

// Pela malha nao se espera pela direta: antes esgotavam-se primeiro DirectFirst (20 s).
func TestTheMeshIsUsedAtOnce(t *testing.T) {
	w := newWorld()
	a, b := w.node(t, rui, mobile), w.node(t, ana, other)
	b.Sync(t.Context(), true)
	meshed(a, b)
	from := time.Now()
	met, err := a.Find(t.Context(), bindnetid.Of(ana), quiet)
	if err != nil || !met.Conn.Relayed() {
		t.Fatal(met, err)
	}
	if waited := time.Since(from); waited > 5*time.Second {
		t.Fatal("esperou pela direta:", waited)
	}
	speaks(t, met.Conn, b.last)
}

// Depois de a malha servir, a direta ainda se faz e chega aos dois como outra ligacao.
func TestADirectLinkFollowsTheMesh(t *testing.T) {
	w := newWorld()
	a, b := w.node(t, rui, "198.51.100.9"), w.node(t, ana, "203.0.113.7")
	b.Sync(t.Context(), true)
	a.Settle = time.Millisecond // a malha ganha sempre
	meshed(a, b)
	met, err := a.Find(t.Context(), bindnetid.Of(ana), quiet)
	if err != nil {
		t.Fatal(err)
	}
	if !met.Conn.Relayed() {
		t.Skip("a direta fez-se antes da malha")
	}
	select {
	case direct := <-a.met:
		if direct.Conn.Relayed() || direct.Peer.Fingerprint != ana || !direct.Searching {
			t.Fatal(direct)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("a direta não chegou a fazer-se")
	}
	select {
	case <-met.Conn.Done():
		t.Fatal("a ligação pela malha caiu antes de a direta se provar")
	default:
	}
}

// Quem so quer uma direta nunca recebe a da malha.
func TestDirectOnlyStaysDirect(t *testing.T) {
	w := newWorld()
	a, b := w.node(t, rui, mobile), w.node(t, ana, other)
	b.Sync(t.Context(), true)
	a.DirectFirst = 100 * time.Millisecond
	meshed(a, b)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if met, err := a.FindDirect(ctx, bindnetid.Of(ana)); err == nil {
		t.Fatal("aceitou", met.Conn.Relayed())
	}
}

func speaks(t *testing.T, from *punch.Conn, accepted <-chan *punch.Conn) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	to := <-accepted
	out, err := from.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = io.WriteString(out, "ola"); out.Close() }()
	in, err := to.Accept(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(in); err != nil || string(got) != "ola" {
		t.Fatal(string(got), err)
	}
}
