package actions

import (
	"context"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
)

// Antes de aceitar vai so o minimo: um unico caminho de resposta, sem o
// gateway (pedido direto) nem os outros canais.
func TestRequestCarriesOnlyOneReturnPath(t *testing.T) {
	netaddr.SetHost(func(_ context.Context, to string) (netaddr.HostInfo, error) {
		return netaddr.HostInfo{Addresses: []string{"10.0.0.5", "192.168.1.9"}, Source: "10.0.0.5"}, nil
	})
	defer netaddr.SetHost(nil)
	me := protocol.Identity{Fingerprint: strings.Repeat("a", 32), NodeName: "A", Gateway: "https://a.exemplo.com", CA: "ca", DiscoverPort: "8531", Visible: true}
	p := model.Pairing{ID: model.NewID(), PublicKey: strings.Repeat("b", 64)}

	direct := requestFor(context.Background(), p, me, model.Terms{Consume: true}, "10.0.0.9:8531")
	if len(direct.Channels) != 1 || direct.Channels[0] != "10.0.0.5:8531" || direct.Gateway != "" {
		t.Fatalf("pedido direto leva %v e gateway %q; devia levar so 10.0.0.5:8531", direct.Channels, direct.Gateway)
	}
	viaGateway := requestFor(context.Background(), p, me, model.Terms{Consume: true}, "https://b.exemplo.com")
	if len(viaGateway.Channels) != 0 || viaGateway.Gateway != me.Gateway {
		t.Fatalf("pedido pelo gateway leva %v e gateway %q; devia levar so o gateway proprio", viaGateway.Channels, viaGateway.Gateway)
	}
}

func TestPendingName(t *testing.T) {
	for _, c := range []struct{ said, channel, want string }{
		{" Casa ", "192.0.2.7:8531", "Casa"},
		{"", "192.0.2.7:8531", "192.0.2.7"},
		{"", "[2001:db8::7]:8531", "2001:db8::7"},
		{"", "https://bindnet.exemplo.com", "bindnet.exemplo.com"},
	} {
		if got := pendingName(c.said, c.channel); got != c.want {
			t.Errorf("pendingName(%q, %q) = %q, esperava %q", c.said, c.channel, got, c.want)
		}
	}
}
