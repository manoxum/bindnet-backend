package media

import (
	"context"
	"database/sql"
	"strings"
)

// All devolve os meios de cada emparelhamento que os tem escolhidos.
func All(ctx context.Context, db *sql.DB) (map[string]Rules, error) {
	rows, err := db.QueryContext(ctx, `SELECT pairing_id::text, services, control, display FROM mesh_session_media`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string]Rules{}
	for rows.Next() {
		var id, services, control, display string
		if err := rows.Scan(&id, &services, &control, &display); err != nil {
			return nil, err
		}
		fallback := Default()
		found[id] = Rules{parse(services, fallback.Services), parse(control, fallback.Control), parse(display, fallback.Display)}
	}
	return found, rows.Err()
}

// Get devolve os meios de um emparelhamento.
func Get(ctx context.Context, db *sql.DB, id string) (Rules, error) {
	found, err := All(ctx, db)
	if rules, ok := found[id]; ok {
		return rules, err
	}
	return Default(), err
}

// Save guarda os tres; rules ja vem conferido (Clean).
func Save(ctx context.Context, db *sql.DB, id string, rules Rules) error {
	_, err := db.ExecContext(ctx, `INSERT INTO mesh_session_media (pairing_id, services, control, display) VALUES ($1::uuid, $2, $3, $4)
ON CONFLICT (pairing_id) DO UPDATE SET services = EXCLUDED.services, control = EXCLUDED.control, display = EXCLUDED.display, updated_at = CURRENT_TIMESTAMP`,
		id, strings.Join(rules.Services, ","), strings.Join(rules.Control, ","), strings.Join(rules.Display, ","))
	return err
}

// PeerServices sao os meios que cada outro no aceita para os servicos dele.
func PeerServices(ctx context.Context, db *sql.DB) (map[string][]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT pairing_id::text, peer_services FROM mesh_session_media WHERE peer_services <> ''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string][]string{}
	for rows.Next() {
		var id, services string
		if err := rows.Scan(&id, &services); err != nil {
			return nil, err
		}
		// Estragada vale o de um no antigo, que nao tem a internet direta.
		found[id] = parse(services, without(all, P2P))
	}
	return found, rows.Err()
}

// SavePeerServices guarda o que o outro no disse e informa se mudou.
func SavePeerServices(ctx context.Context, db *sql.DB, id string, services []string) (bool, error) {
	cleaned, err := clean(Known(services))
	if err != nil { // um Bindnet antigo nao o diz: aceita por todos
		cleaned = nil
	}
	result, err := db.ExecContext(ctx, `INSERT INTO mesh_session_media (pairing_id, peer_services) SELECT $1::uuid, $2 WHERE $2 <> '' OR EXISTS (SELECT 1 FROM mesh_session_media WHERE pairing_id = $1::uuid)
ON CONFLICT (pairing_id) DO UPDATE SET peer_services = EXCLUDED.peer_services WHERE mesh_session_media.peer_services <> EXCLUDED.peer_services`,
		id, strings.Join(cleaned, ","))
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed > 0, err
}
