package media

import (
	"context"
	"database/sql"
	"slices"
)

// DirectServices sao os nos com quem os servicos podem ir pela internet direta:
// aceita-a este no e o outro disse que tambem. Um no antigo nunca o diz.
func DirectServices(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	mine, err := All(ctx, db)
	if err != nil {
		return nil, err
	}
	theirs, err := PeerServices(ctx, db)
	if err != nil {
		return nil, err
	}
	both := map[string]bool{}
	for id, services := range theirs {
		rules, chosen := mine[id]
		if !chosen {
			rules = Default()
		}
		if slices.Contains(services, P2P) && slices.Contains(rules.Services, P2P) {
			both[id] = true
		}
	}
	return both, nil
}
