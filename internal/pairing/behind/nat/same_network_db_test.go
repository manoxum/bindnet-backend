package nat

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/reverse"
	"bindnet/backend/internal/pairing/store"
)

// Na mesma rede, sem NAT, so o da frente com gateway: o outro recomeca e ainda nao sabe que
// chegam ca. Nao se esconde logo, e se se esconder, a rede local volta sozinha.
func TestOnTheSameNetworkNothingStaysReversed(t *testing.T) {
	ctx := context.Background()
	front, plain := apart(t, false)
	front.Node.Ways.SealedPort, plain.Node.Ways.SealedPort = "", ""
	entrance(t, front)
	id := agree(t, plain, front, "https://example.com", "app.b.bnet.com", "flowcore.a.bnet.com")
	until(t, "sem rede local, abre-se pelo gateway", func() bool { return front.Node.Ways.Reverse.Has(id, media.Gateway) })

	wire(t, "192.0.2.1:443", front.tls.Listener.Addr().String())
	wire(t, "192.0.2.2:443", plain.tls.Listener.Addr().String())
	for one, channel := range map[*side]string{front: "192.0.2.2:8531", plain: "192.0.2.1:8531"} {
		p := state(t, one, id)
		p.Channels = []string{channel}
		if err := store.Save(ctx, one.Node.DB, p); err != nil {
			t.Fatal(err)
		}
	}
	pf := state(t, front, id)
	cost := func(kind string) time.Duration {
		ask(t, front, pf, "app.b.bnet.com")
		var all []time.Duration
		for range 500 {
			started := time.Now()
			if status := ask(t, front, pf, "app.b.bnet.com"); status != http.StatusOK {
				t.Fatal(kind, status)
			}
			all = append(all, time.Since(started))
		}
		slices.Sort(all)
		t.Logf("%s: mediana %v, p95 %v", kind, all[250], all[475])
		return all[250]
	}

	// O pior: ja se deu como escondido. O primeiro pedido vai pela ligacao dele e a
	// pergunta a parte descobre a rede local.
	plain.Node.Reach.Forget(id)
	front.Node.Ways.Reverse.Keep(func(string) bool { return false })
	node.Restarted(2 * time.Minute)
	defer node.Restarted(2 * time.Minute)
	until(t, "nao abriu pela rede local", func() bool { return front.Node.Ways.Reverse.Has(id, media.Network) })
	if first := front.Node.Ways.Channels(pf)[0]; !reverse.IsChannel(first) {
		t.Fatal("sem saber se a rede local responde, vai-se pelo que ele abriu", first)
	}
	before := cost("pela ligacao dele")
	until(t, "a rede local respondeu e nao passou a frente", func() bool { return front.Node.Ways.Channels(pf)[0] == "192.0.2.2:8531" })
	front.Reconciler.SyncOnce(ctx)
	if !plain.Node.Reach.HeardLately(id) {
		t.Fatal("o outro nao soube que ja chegam la")
	}
	for end := time.Now().Add(30 * time.Second); front.Node.Ways.Reverse.Has(id, media.Network); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("as ligacoes em espera ficaram abertas")
		}
	}
	after := cost("rede local direta")

	// Recomecado ha pouco: na rede local espera, sem abrir nada.
	front.Node.Ways.Reverse.Keep(func(string) bool { return false })
	node.Restarted(0)
	plain.Node.Reach.Forget(id)
	time.Sleep(3 * time.Second)
	if front.Node.Ways.Reverse.Within(id, time.Minute) {
		t.Fatal("deu-se como escondido logo ao arrancar")
	}
	front.Reconciler.SyncOnce(ctx)
	node.Restarted(2 * time.Minute)
	time.Sleep(2 * time.Second)
	if front.Node.Ways.Reverse.Within(id, time.Minute) || !plain.Node.Reach.HeardLately(id) {
		t.Fatal("abriu ligacoes com o outro a chegar ca")
	}
	if first := front.Node.Ways.Channels(pf)[0]; first != "192.0.2.2:8531" || after > 2*before+5*time.Millisecond {
		t.Fatal(first, before, after)
	}
}
