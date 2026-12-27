package remotecontrol

// PIN: abre so a quem esta perto (rede local, USB ou Bluetooth). O acordo que ele abre
// fica «perto»: enquanto valer, nao passa pela internet. De fora entra-se com a senha.

import (
	"context"
	"net/http"
	"net/netip"
	"slices"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/protocol"
)

const (
	minPIN = 4
	maxPIN = 12
)

func validPIN(pin string) bool {
	return len(pin) >= minPIN && len(pin) <= maxPIN && !slices.ContainsFunc([]byte(pin), func(c byte) bool { return c < '0' || c > '9' })
}

// arrivedNear: o pedido veio da mesma casa. Na duvida, nao.
func arrivedNear(ctx context.Context, r *http.Request, p pairing.Pairing, pairings *pairing.Service) bool {
	source, err := netip.ParseAddr(protocol.RequestSource(r))
	if err != nil {
		return false
	}
	source = source.Unmap()
	if !source.IsPrivate() && !source.IsLoopback() && !source.IsLinkLocalUnicast() {
		return false // a rede local de um router com portas abertas mostra enderecos publicos
	}
	return slices.Contains([]string{media.Network, media.USB, media.Bluetooth}, pairings.RequestMedium(ctx, r, p))
}

// reach sao os meios por onde este acordo pode mesmo ir.
func (g Grant) reach() media.Rules {
	rules := g.Media
	if g.Near {
		rules.Control, rules.Display = nearby(rules.Control), nearby(rules.Display)
	}
	return rules
}

// nearby tira a internet. Uma lista vazia contaria como «todos» no agente.
func nearby(accepted []string) []string {
	left := slices.DeleteFunc(slices.Clone(accepted), func(name string) bool { return name == media.Gateway || name == media.P2P })
	if len(left) == 0 {
		return []string{""}
	}
	return left
}
