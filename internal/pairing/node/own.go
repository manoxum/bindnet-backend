package node

import (
	"context"
	"fmt"
	"slices"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/store"
)

// CheckOwnServices garante que so se oferecem nomes expostos na malha.
func (s *Node) CheckOwnServices(ctx context.Context, services []string) error {
	for _, name := range services {
		var exists bool
		if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mesh_exposures WHERE fqdn = $1)`, name).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return fmt.Errorf("%s não é um serviço exposto na malha por este Bindnet", name)
		}
	}
	return nil
}

// sourceLocal: nomes que so existem para quem recebe todos os servicos locais (ver
// model.Pairing.OfferLocal e exposure/registry).
const sourceLocal = "local"

// exposedName e um nome exposto na malha; private so se mostra a quem recebe tudo.
type exposedName struct {
	name    string
	private bool
}

func (s *Node) exposedNames(ctx context.Context) ([]exposedName, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT lower(fqdn), source = $1 FROM mesh_exposures ORDER BY 1`, sourceLocal)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var names []exposedName
	for rows.Next() {
		var item exposedName
		if err := rows.Scan(&item.name, &item.private); err != nil {
			return nil, err
		}
		names = append(names, item)
	}
	return names, rows.Err()
}

// ExposedTo sao os nomes expostos que p pode usar agora, conforme a oferta guardada.
func (s *Node) ExposedTo(ctx context.Context, p model.Pairing) ([]string, error) {
	all, err := s.exposedNames(ctx)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, item := range all {
		if allowed(p, item) {
			names = append(names, item.name)
		}
	}
	return names, nil
}

func allowed(p model.Pairing, item exposedName) bool {
	if p.OfferAll {
		return p.OfferLocal || !item.private
	}
	return slices.Contains(p.OfferServices, item.name)
}

// offersExposed decide pelo nome exposto mais certo que cobre host: ter recebido
// loja.zona nao da admin.loja.zona, se esse for outro servico que so outro recebe.
func offersExposed(p model.Pairing, names []exposedName, host string) bool {
	var best exposedName
	for _, item := range names {
		if len(item.name) > len(best.name) && model.Covers(item.name, host) {
			best = item
		}
	}
	if best.private && !allowed(p, best) {
		return false
	}
	if !p.OfferAll {
		return p.Offers(host)
	}
	return p.OfferEnabled && best.name != ""
}

func (s *Node) ActiveWith(ctx context.Context, fingerprint string) (bool, error) {
	pairings, err := store.List(ctx, s.DB)
	if err != nil {
		return false, err
	}
	for _, p := range pairings {
		if p.PeerFingerprint == fingerprint && p.State == model.StateActive {
			return true, nil
		}
	}
	return false, nil
}
