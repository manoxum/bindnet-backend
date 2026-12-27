package pairing

import (
	"context"
	"iter"
	"net/http"
	"strings"

	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/protocol"
)

// Os caminhos ate aos servicos e a API de outro no, sempre pela mesma ordem:
// rede local, internet direta, gateway. Quem os usa esta em peer_calls.go.

// Direct leva pedidos pela internet direta (ver meshdirect).
type Direct = node.Direct

// ErrNoDirect: sem internet direta agora, e nada chegou a sair.
var ErrNoDirect = node.ErrNoDirect

// Sent diz se um pedido ao outro no chegou a ter ligacao.
type Sent = protocol.Sent

// HeaderFinal marca uma recusa que vale por qualquer caminho.
const HeaderFinal = protocol.HeaderFinal

// SetDirect liga a internet direta.
func (s *Service) SetDirect(direct Direct) { s.e.Node.SetDirect(direct) }

// Direct devolve a internet direta.
func (s *Service) Direct() Direct { return s.e.Node.Direct() }

// Path e um caminho ate a API do outro no; Over, quando existe, e quem leva os
// pedidos (senao, o cliente de quem chama).
type Path struct {
	Base   string
	Over   http.RoundTripper
	missed func()
}

// Missed lembra que por aqui nao houve resposta: por um bocado, fica para o fim.
func (p Path) Missed() {
	if p.missed != nil {
		p.missed()
	}
}

type overDirect struct {
	direct Direct
	p      Pairing
}

func (o overDirect) RoundTrip(r *http.Request) (*http.Response, error) {
	return o.direct.RoundTrip(o.p, r)
}

// PeerPaths da os caminhos para a API do outro no, a medida que sao precisos.
// Acrescente o sufixo a Base (por exemplo "/<id>/files/shared"). Os enderecos da
// rede local tentam-se ao mesmo tempo e so vem os que aceitam ligacoes; os que
// falharam ha pouco so se tentam outra vez se nada mais servir.
func (s *Service) PeerPaths(ctx context.Context, p Pairing) iter.Seq[Path] {
	baseOf := func(channel string) string { return netaddr.Base(channel, s.e.Node.PanelPort) }
	return func(yield func(Path) bool) {
		lan, gateways := channels(p)
		fresh, resting := s.lan.Split(lan)
		local := func(list []string) bool {
			for channel := range s.lan.Open(ctx, list, baseOf) {
				if !yield(Path{Base: baseOf(channel), missed: func() { s.lan.Miss(channel) }}) {
					return false
				}
			}
			return true
		}
		if !local(fresh) {
			return
		}
		if !p.Mobile && !yield(Path{Base: "https://" + DirectDomain + "/_bindnet/pairing", Over: overDirect{s.Direct(), p}}) {
			return
		}
		for _, channel := range gateways {
			if base := baseOf(channel); base != "" && !yield(Path{Base: base}) {
				return
			}
		}
		local(resting)
	}
}

func channels(p Pairing) (lan, gateways []string) {
	for _, channel := range netaddr.Ordered(p) {
		if strings.HasPrefix(channel, "https://") {
			gateways = append(gateways, channel)
		} else {
			lan = append(lan, channel)
		}
	}
	return lan, gateways
}

// RequestMedium e o meio por onde chegou um pedido do no p a API entre nos
// (/api/mesh/pairing/{id}/...), para o comparar com os meios aceites.
func (s *Service) RequestMedium(ctx context.Context, r *http.Request, p Pairing) string {
	return s.e.Gate.PeerMedium(ctx, r, p)
}
