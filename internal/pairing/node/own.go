package node

import (
	"context"
	"fmt"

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

// Exposed sao os nomes que este no expoe na malha agora.
func (s *Node) Exposed(ctx context.Context) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT lower(fqdn) FROM mesh_exposures ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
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
