package meshtunnel

import (
	"context"
	"slices"

	"bindnet/backend/internal/meshtunnel/reversed"
	"bindnet/backend/internal/meshtunnel/tunnels"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
)

// SetPairings liga os emparelhamentos: so ganham tunel os nomes que um
// Bindnet emparelhado (ativo e dentro da validade) oferece a este no.
func (s *Service) SetPairings(p *pairing.Service) {
	s.pairings = p
	p.SetCatalog(s.Catalog)
}

// withReversed junta as rotas dos nos atras de um NAT (ver reversed).
func (s *Service) withReversed(ctx context.Context, routes []tunnels.RemoteRoute) ([]tunnels.RemoteRoute, error) {
	if s.pairings == nil {
		return routes, nil
	}
	live, err := s.pairings.Live(ctx)
	if err != nil {
		return nil, err
	}
	return reversed.Join(routes, live, s.pairings.ReversedFor), nil
}

// withPairings filtra os tuneis pelos emparelhamentos ativos e junta a cada um o
// segredo com que o nginx pede ao backend que leve o pedido. Sem servico de
// emparelhamento, nenhum tunel.
func (s *Service) withPairings(ctx context.Context, candidates []tunnels.Tunnel, routes []tunnels.RemoteRoute) ([]tunnels.Tunnel, error) {
	if s.pairings == nil {
		return nil, nil
	}
	live, err := s.pairings.Live(ctx)
	if err != nil {
		return nil, err
	}
	byFingerprint := map[string]pairing.Pairing{}
	for _, p := range live {
		if p.PeerOfferEnabled {
			byFingerprint[p.PeerFingerprint] = p
		}
	}
	accepted, err := s.pairings.PeerServiceMedia(ctx)
	if err != nil {
		return nil, err
	}
	direct, err := s.pairings.DirectServices(ctx)
	if err != nil {
		return nil, err
	}
	owners := map[string]string{}
	for _, route := range routes {
		owners[route.Domain] = route.OwnerFP
	}
	var result []tunnels.Tunnel
	for _, tunnel := range candidates {
		p, ok := byFingerprint[owners[tunnel.Domain]]
		if !ok || p.PeerCA == "" { // sem a CA do dono nao se saberia quem responde
			continue
		}
		var names []string
		for _, name := range tunnel.Names {
			if pairing.PeerOffers(p, name) {
				names = append(names, name)
			}
		}
		if len(names) == 0 {
			continue
		}
		if tunnel = reachable(tunnel, accepted[p.ID], direct[p.ID]); !tunnel.Leads() {
			continue
		}
		tunnel.Names, tunnel.Pairing, tunnel.Token = names, p.ID, pairing.EdgeToken(p.ID, p.SharedKey)
		result = append(result, tunnel)
	}
	return result, nil
}

// reachable tira do tunel as entradas que o dono nao aceita (nil = todas) e
// junta-lhe a internet direta quando os dois a aceitam.
func reachable(tunnel tunnels.Tunnel, accepted []string, direct bool) tunnels.Tunnel {
	tunnel.Direct = direct
	if accepted == nil {
		return tunnel
	}
	if !slices.Contains(accepted, media.Gateway) {
		tunnel.Gateway = ""
	}
	if !media.Direct(accepted) {
		tunnel.Hops = nil
	}
	return tunnel
}
