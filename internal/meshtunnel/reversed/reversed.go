// Package reversed da tunel aos servicos dos nos a que so se chega pelas ligacoes que
// eles abrem ate este (ver pairing/behind): o dns-provider nao os consegue consultar.
package reversed

import (
	"bindnet/backend/internal/meshtunnel/tunnels"
	"bindnet/backend/internal/pairing"
)

// Join junta os nomes que o dono ofereceu na resposta assinada, os mesmos a que os
// tuneis ja se limitam. Nunca tira um nome a uma rota ativa: quem ja o serve continua.
func Join(routes []tunnels.RemoteRoute, live []pairing.Pairing, reversed func(id string) bool) []tunnels.RemoteRoute {
	taken := map[string]bool{}
	for _, route := range routes {
		if route.State == "ok" {
			taken[route.Domain] = true
		}
	}
	for _, p := range live {
		if p.Mobile || !p.PeerOfferEnabled || !reversed(p.ID) {
			continue
		}
		for _, name := range p.PeerOfferServices {
			if taken[name] {
				continue
			}
			taken[name] = true
			routes = append(routes, tunnels.RemoteRoute{Domain: name, Owner: p.PeerName, OwnerFP: p.PeerFingerprint, NextHops: p.Channels, Source: p.ID, State: "ok", Opened: true})
		}
	}
	return routes
}
