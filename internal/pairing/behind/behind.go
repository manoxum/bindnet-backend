// Package behind junta dois Bindnets quando um nao tem por onde receber ligacoes do outro:
// esta atras do NAT de outro aparelho (um computador ligado ao celular que esta no hotspot
// do outro), ou so se encontram pela internet e ele nao tem gateway. O de tras chega ao
// da frente, e nunca o contrario: e ele quem abre todas as ligacoes.
//
//   - Por emparelhar e na rede local, anuncia-se (announce.go); a um pedido seu, abre uma
//     ligacao para a resposta (asked.go). Por ali so passam os passos do emparelhamento
//     (served.go).
//   - Emparelhado, deixa ligacoes assinadas em espera (hold.go), que o outro usa como se
//     ligasse para ca.
//
// O que recebe umas e outras esta em routes.go e asked.go; o que as guarda, em reverse.
package behind

import (
	"context"
	"net/http"

	"bindnet/backend/internal/pairing/access"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/node"
)

// Behind abre e recebe estas ligacoes.
type Behind struct {
	*node.Node
	Gate *access.Gate
	// Upstream procura Bindnets nos routers privados acima deste computador.
	Upstream model.Locator
	// Version e MinCompatible vao no anuncio, como em /discover/info.
	Version, MinCompatible string

	// api e a API entre nos deste backend, que o anuncio atende (ver served.go).
	api    http.Handler
	keeper keeper
}

// Run mantem o anuncio e as ligacoes em espera.
func (s *Behind) Run(ctx context.Context) {
	go s.keep(ctx)
	s.announce(ctx)
}
