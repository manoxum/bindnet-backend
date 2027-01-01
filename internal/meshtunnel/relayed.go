package meshtunnel

import (
	"context"
	"net"

	"bindnet/backend/internal/hotspot/store/settings"
	"bindnet/backend/internal/meshtunnel/tunnels"
	"bindnet/backend/internal/meshtunnel/tunnels/neighbours"
	"bindnet/backend/internal/meshtunnel/zones"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/netaddr"
)

// withRelayed junta o que chega a este no por intermedio de um par, que tem de
// provar quem e com a CA que enviou no emparelhamento.
func (s *Service) withRelayed(ctx context.Context, direct []tunnels.Tunnel, allowed zones.Scope) ([]tunnels.Tunnel, error) {
	routes, err := s.pairings.RelayRoutes(ctx)
	if err != nil {
		return nil, err
	}
	accepted, err := s.pairings.PeerServiceMedia(ctx)
	if err != nil {
		return nil, err
	}
	internet, err := s.pairings.DirectServices(ctx)
	if err != nil {
		return nil, err
	}
	type path struct{ via, owner string }
	groups, order := map[path][]tunnels.RemoteRoute{}, []pairing.RelayRoute{}
	for _, route := range routes {
		if route.Unused != "" || route.Via.PeerCA == "" {
			continue
		}
		key := path{route.Via.ID, route.OwnerFingerprint}
		if groups[key] == nil {
			order = append(order, route)
		}
		groups[key] = append(groups[key], tunnels.RemoteRoute{Domain: route.Service, Owner: route.Owner, OwnerFP: route.OwnerFingerprint,
			NextHops: append(route.Via.Channels, route.Via.ManualChannels...), Gateway: route.Via.PeerGateway, Source: route.Via.ID, State: "ok"})
	}
	var relayed []tunnels.Tunnel
	for _, route := range order {
		via := route.Via
		for _, tunnel := range tunnels.Desired(groups[path{via.ID, route.OwnerFingerprint}], allowed) {
			if tunnel = reachable(tunnel, accepted[via.ID], internet[via.ID]); !tunnel.Leads() {
				continue
			}
			tunnel.Via, tunnel.RelayTo = via.PeerName, route.OwnerFingerprint
			tunnel.Pairing, tunnel.Token = via.ID, pairing.EdgeToken(via.ID, via.SharedKey)
			relayed = append(relayed, tunnel)
		}
	}
	return tunnels.Separate(direct, relayed), nil
}

// refused junta os vizinhos que nao podem usar os tuneis. Sem resposta do worker
// fica o que ja se sabia: uma falha passageira nao pode abrir os tuneis.
func (s *Service) refused(ctx context.Context) (neighbours.List, error) {
	if info, ok := netaddr.LookupHost(ctx, ""); ok {
		s.addresses = info.Addresses
	}
	hotspot, err := settings.Get(ctx, s.db)
	if err != nil {
		return neighbours.List{}, err
	}
	live, err := s.pairings.Live(ctx)
	if err != nil {
		return neighbours.List{}, err
	}
	var peers []string
	for _, p := range live {
		if p.Mobile {
			continue // o celular do dono, ligado ao hotspot, usa os tuneis como os outros clientes
		}
		for _, address := range tunnels.HopIPs(append(p.Channels, p.ManualChannels...)) {
			// Um par nao fecha os tuneis a este computador anunciando o IP dele.
			if !netaddr.IsHostOwn(net.ParseIP(address)) {
				peers = append(peers, address)
			}
		}
	}
	return neighbours.New(s.addresses, hotspot["HOTSPOT_GATEWAY"], peers), nil
}

// complete junta aos tuneis diretos os repassados e fecha todos aos vizinhos.
func (s *Service) complete(ctx context.Context, direct []tunnels.Tunnel, allowed zones.Scope, receiving bool) ([]tunnels.Tunnel, error) {
	if s.pairings == nil {
		return direct, nil
	}
	all := direct
	if receiving {
		joined, err := s.withRelayed(ctx, direct, allowed)
		if err != nil {
			return nil, err
		}
		all = joined
	}
	refused, err := s.refused(ctx)
	for i := range all {
		all[i].Neighbours = refused
	}
	if err != nil {
		return all, err
	}
	return s.withLocalNames(ctx, all, allowed)
}
