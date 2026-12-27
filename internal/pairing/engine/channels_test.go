package engine

import (
	"context"
	"net"
	"net/http"
	"testing"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/store"
)

// Reforco de canal: so entra um canal que chega mesmo ao Bindnet emparelhado
// (resposta assinada com a chave do emparelhamento) e sobrevive a sincronizacao.
func TestAddChannelChecksReachability(t *testing.T) {
	a, _, id, serverB := pairedNodes(t)
	ctx := context.Background()
	forward(t, "127.0.0.4", a.Node.Ways.SealedPort, secure[serverB].Listener.Addr().String()) // chega a B
	serveOn(t, "127.0.0.6", a.Node.Ways.SealedPort, http.NotFoundHandler())                   // outro servidor

	if _, err := a.Actions.AddChannel(ctx, id, "127.0.0.5:8531"); err == nil {
		t.Fatal("canal sem ninguem a escutar foi aceite")
	}
	if _, err := a.Actions.AddChannel(ctx, id, "127.0.0.6:8531"); err == nil {
		t.Fatal("canal de outro servidor foi aceite")
	}
	if _, err := a.Actions.AddChannel(ctx, id, "127.0.0.1:8531"); err == nil {
		t.Fatal("canal ja guardado foi aceite outra vez")
	}
	p, err := a.Actions.AddChannel(ctx, id, "127.0.0.4:8531")
	if err != nil || len(p.ManualChannels) != 1 || p.ManualChannels[0] != "127.0.0.4:8531" {
		t.Fatalf("canal valido recusado: %v %v", p.ManualChannels, err)
	}
	a.Reconciler.SyncOnce(ctx)
	p, _ = store.Get(ctx, a.Node.DB, id)
	if len(p.ManualChannels) != 1 || !netaddr.Contains(netaddr.Ordered(p), "127.0.0.4:8531") {
		t.Fatalf("a sincronizacao perdeu o canal acrescentado a mao: %v", p.ManualChannels)
	}
	if p, err = a.Actions.RemoveChannel(ctx, id, "127.0.0.4:8531"); err != nil || len(p.ManualChannels) != 0 {
		t.Fatalf("remover canal: %v %v", p.ManualChannels, err)
	}
}

// A lista de canais diz qual funciona: so o que chega ao Bindnet certo com a
// chave do emparelhamento conta.
func TestProbeChannelsMarksWorkingOne(t *testing.T) {
	a, _, id, _ := pairedNodes(t)
	setChannels(t, a, id, "127.0.0.9:8531", "127.0.0.1:8531")
	statuses, err := a.Actions.ProbeChannels(context.Background(), id)
	if err != nil || len(statuses) != 2 {
		t.Fatalf("%v %v", statuses, err)
	}
	for _, status := range statuses {
		if want := status.Channel == "127.0.0.1:8531"; status.Working != want || (!status.Working && status.Error == "") {
			t.Fatalf("canal %s: funcional=%v erro=%q", status.Channel, status.Working, status.Error)
		}
	}
}

// privateIPv4 e um endereco de rede deste computador (o pedido so vai a esses).
func privateIPv4(t *testing.T) string {
	addresses, _ := net.InterfaceAddrs()
	for _, address := range addresses {
		if network, ok := address.(*net.IPNet); ok && network.IP.To4() != nil && network.IP.IsPrivate() {
			return network.IP.String()
		}
	}
	t.Skip("sem endereco de rede privado")
	return ""
}

// O IP de B mudou: A reencontra-o pelo fingerprint e so o aceita porque B
// prova a chave do emparelhamento.
func TestPeerRelocatedByFingerprint(t *testing.T) {
	a, _, id, _ := pairedNodes(t)
	ctx := context.Background()
	setChannels(t, a, id, "127.0.0.9:8531") // ninguem escuta aqui
	a.Reconciler.SetLocator(func(context.Context) ([]model.Found, error) {
		return []model.Found{
			{Address: "127.0.0.1:8531", Fingerprint: "cccccccccccccccccccccccccccccccc"},
			{Address: "127.0.0.1:8531", Fingerprint: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
		}, nil
	})
	a.Reconciler.SyncOnce(ctx)
	p, _ := store.Get(ctx, a.Node.DB, id)
	if p.State != model.StateActive || len(p.Channels) == 0 || p.Channels[0] != "127.0.0.1:8531" {
		t.Fatalf("estado %s, canais %v: devia estar ativo e reencontrado em 127.0.0.1:8531", p.State, p.Channels)
	}
}

// Um IP antigo que passou para outro servidor responde 404 a tudo: isso nao
// e o outro Bindnet a recusar, o emparelhamento nao se revoga.
func TestStaleChannelAnsweringNotFoundDoesNotRevoke(t *testing.T) {
	a, _, id, _ := pairedNodes(t)
	ctx := context.Background()
	serveOn(t, "127.0.0.3", a.Node.Ways.SealedPort, http.NotFoundHandler())
	setChannels(t, a, id, "127.0.0.3:8531")
	a.Reconciler.SyncOnce(ctx)
	p, _ := store.Get(ctx, a.Node.DB, id)
	if p.State != model.StateActive {
		t.Fatalf("estado %s: o 404 de outro servidor revogou o emparelhamento", p.State)
	}
}
