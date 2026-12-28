package remotecontrol

// PIN: abre so a quem esta perto (rede local, USB ou Bluetooth). O acordo que ele abre
// fica «perto»: enquanto valer, nao passa pela internet. De fora entra-se com a senha.

import (
	"context"
	"net/http"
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

// arrival diz como chegou um pedido (pairing.Service).
type arrival interface {
	RequestMedium(context.Context, *http.Request, pairing.Pairing) string
	Tunnelled(*http.Request) bool
}

// arrivedNear: o pedido veio da mesma casa. Na duvida, nao.
func arrivedNear(ctx context.Context, r *http.Request, p pairing.Pairing, pairings arrival) bool {
	// A rede local de um router com portas abertas mostra enderecos publicos; e um fio que
	// este no abriu para fora mostra o dele proprio, venha quem vier do outro lado.
	if !media.Local(protocol.RequestSource(r)) || pairings.Tunnelled(r) {
		return false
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
