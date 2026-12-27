package netaddr

import (
	"slices"
	"testing"

	"bindnet/backend/internal/pairing/model"
)

func TestDirectOnlyDropsTheGateway(t *testing.T) {
	p := model.Pairing{Channels: []string{"192.168.1.2:4579", "https://gw.example"}, ManualChannels: []string{"https://outro.example"}, PeerGateway: "https://gw.example"}
	if got := Ordered(DirectOnly(p)); !slices.Equal(got, []string{"192.168.1.2:4579"}) {
		t.Fatal(got)
	}
}
