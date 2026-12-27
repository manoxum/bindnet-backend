package panel

import (
	"context"

	"bindnet/backend/internal/meshrelay"
	"bindnet/backend/internal/pairing"
)

func overview(ctx context.Context, pairings *pairing.Service, relay *meshrelay.Relay) (Overview, error) {
	view := Overview{Offers: []OfferView{}, Received: []ReceivedView{}, Targets: []TargetView{}}
	links, err := pairings.RelayLinks(ctx)
	if err != nil {
		return view, err
	}
	for _, link := range links {
		view.Offers = append(view.Offers, OfferView{PairingID: link.PairingID, To: link.To.PeerName, Service: link.Service, Owner: link.Owner.PeerName,
			OwnerFingerprint: link.OwnerFingerprint, Reason: link.Reason, Usage: relay.Usage(link.PairingID, link.Service)})
	}
	if view.Choices, err = pairings.RelayChoices(ctx); err != nil {
		return view, err
	}
	routes, err := pairings.RelayRoutes(ctx)
	if err != nil {
		return view, err
	}
	for _, route := range routes {
		view.Received = append(view.Received, ReceivedView{Service: route.Service, Owner: route.Owner, Via: route.Via.PeerName, ViaPairingID: route.Via.ID, Unused: route.Unused})
	}
	targets, err := pairings.RelayTargets(ctx)
	if err != nil {
		return view, err
	}
	for _, target := range targets {
		use := pairings.RelayUse(target)
		view.Targets = append(view.Targets, TargetView{Service: target.Service, Node: target.Node, Via: target.Via.PeerName, ViaPairingID: target.Via.ID, Requests: use.Requests, LastAt: use.LastAt})
	}
	return view, nil
}
