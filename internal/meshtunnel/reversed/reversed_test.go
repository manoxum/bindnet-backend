package reversed

import (
	"testing"

	"bindnet/backend/internal/meshtunnel/tunnels"
	"bindnet/backend/internal/pairing"
)

func TestJoin(t *testing.T) {
	routes := []tunnels.RemoteRoute{{Domain: "velho.bnet.com", State: "stale"}, {Domain: "outro.bnet.com", OwnerFP: "c", State: "ok"}}
	live := []pairing.Pairing{
		{ID: "b", PeerFingerprint: "b", PeerOfferEnabled: true, PeerOfferServices: []string{"app.bnet.com", "velho.bnet.com", "outro.bnet.com"}},
		{ID: "longe", PeerFingerprint: "d", PeerOfferEnabled: true, PeerOfferServices: []string{"longe.bnet.com"}},
		{ID: "b", PeerFingerprint: "e", PeerOfferServices: []string{"calado.bnet.com"}},
	}
	owners := map[string]string{}
	for _, route := range Join(routes, live, func(id string) bool { return id == "b" }) {
		if route.State == "ok" {
			if route.OwnerFP == "b" && !(tunnels.Tunnel{Opened: route.Opened}).Leads() {
				t.Error("sem endereco nenhum do dono, o tunel desaparecia:", route.Domain)
			}
			owners[route.Domain] = route.OwnerFP
		}
	}
	if len(owners) != 3 || owners["app.bnet.com"] != "b" || owners["velho.bnet.com"] != "b" || owners["outro.bnet.com"] != "c" {
		t.Fatal(owners)
	}
}
