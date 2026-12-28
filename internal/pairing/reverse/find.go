package reverse

import (
	"net"
	"slices"

	"bindnet/backend/internal/pairing/model"
)

// At e o anuncio com este nome de canal; nil se nao houver.
func (h *Hub) At(channel string) *Link {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.links[channel]
}

// For diz por que anuncio se chega ao no de um emparelhamento por concluir ("" sem
// nenhum): o que a pessoa escolheu na busca, ou o que veio do endereco de onde o
// pedido chegou, ou a que quem pediu abriu para a resposta. De outro endereco podia ser alguem a fazer-se passar por ele.
func (h *Hub) For(p model.Pairing) string {
	if asked := Channel(p.ID); h.At(asked) != nil {
		return asked
	}
	for _, channel := range p.Channels {
		if l := h.At(channel); l != nil && l.met != "" {
			return channel
		}
	}
	if p.PeerFingerprint == "" {
		return ""
	}
	name := Channel(p.PeerFingerprint)
	l := h.At(name)
	if l == nil {
		return ""
	}
	if slices.ContainsFunc(p.Channels, func(channel string) bool {
		host, _, _ := net.SplitHostPort(channel)
		return channel == name || host == l.Source
	}) {
		return name
	}
	return ""
}
