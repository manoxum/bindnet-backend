package relay

import (
	"context"
	"slices"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/store"
)

// Route e um servico de um terceiro que chega a este no (A) por Via. Unused
// vazio quer dizer que e este o caminho usado; senao diz porque nao.
type Route struct {
	protocol.RelayService
	Via    model.Pairing
	Unused string
}

const (
	unusedDirect = "Usa-se o emparelhamento direto."
	unusedOther  = "Usa-se outro caminho para o mesmo serviço."
)

// choose decide o caminho de cada servico, sempre da mesma forma: o
// emparelhamento direto ganha; entre intermediarios, primeiro os que respondem
// e depois o emparelhamento mais antigo.
func choose(live []model.Pairing, said map[string]Said, failing func(string) bool) []Route {
	ordered := slices.Clone(live)
	slices.SortStableFunc(ordered, func(a, b model.Pairing) int {
		if failing(a.ID) != failing(b.ID) {
			if failing(a.ID) {
				return 1
			}
			return -1
		}
		if order := a.CreatedAt.Compare(b.CreatedAt); order != 0 {
			return order
		}
		if a.ID < b.ID {
			return -1
		}
		return 1
	})
	routes, taken := []Route{}, map[string]bool{}
	for _, via := range ordered {
		if via.Mobile {
			continue
		}
		for _, service := range said[via.ID].Services {
			route := Route{RelayService: service, Via: via}
			direct := slices.ContainsFunc(live, func(p model.Pairing) bool { return model.PeerOffers(p, service.Service) })
			switch {
			case direct:
				route.Unused = unusedDirect
			case taken[service.Service]:
				route.Unused = unusedOther
			default:
				taken[service.Service] = true
			}
			routes = append(routes, route)
		}
	}
	return routes
}

// Routes devolve tudo o que chega repassado a este no.
func (s *Relay) Routes(ctx context.Context) ([]Route, error) {
	pairings, err := store.List(ctx, s.DB)
	if err != nil {
		return nil, err
	}
	said, err := listSaid(ctx, s.DB)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	live := slices.DeleteFunc(pairings, func(p model.Pairing) bool { return !p.Live(now) })
	return choose(live, said, s.Reach.IsFailing), nil
}
