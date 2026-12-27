package relay

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
)

// Said e o que um par disse no ultimo status assinado.
type Said struct {
	// Aware: conhece a repartilha (sabe reconhecer um acesso a favor de outro).
	Aware    bool
	Services []protocol.RelayService
	Targets  []protocol.RelayTarget
}

func listSaid(ctx context.Context, db *sql.DB) (map[string]Said, error) {
	rows, err := db.QueryContext(ctx, `SELECT pairing_id::text, aware, services, targets FROM mesh_relay_peers`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	said := map[string]Said{}
	for rows.Next() {
		var id string
		var item Said
		var services, targets []byte
		if err := rows.Scan(&id, &item.Aware, &services, &targets); err != nil {
			return nil, err
		}
		if json.Unmarshal(services, &item.Services) != nil || json.Unmarshal(targets, &item.Targets) != nil {
			continue
		}
		said[id] = item
	}
	return said, rows.Err()
}

// Heard guarda o que o par disse e informa se algo mudou. message vazia (um
// Bindnet antigo) apaga o que houvesse.
func (s *Relay) Heard(ctx context.Context, p model.Pairing, message *protocol.RelayMessage) (bool, error) {
	me, err := s.Identity(ctx)
	if err != nil {
		return false, err
	}
	now := Said{Services: []protocol.RelayService{}, Targets: []protocol.RelayTarget{}}
	if message != nil && !p.Mobile {
		now = Said{Aware: true, Services: clean(message.Services, me.Fingerprint, p.PeerFingerprint), Targets: cleanTargets(message.Targets)}
	}
	said, err := listSaid(ctx, s.DB)
	if err != nil {
		return false, err
	}
	before, known := said[p.ID]
	if known && before.Aware == now.Aware && slices.Equal(before.Services, now.Services) && slices.Equal(before.Targets, now.Targets) {
		return false, nil
	}
	if !known && !now.Aware {
		return false, nil
	}
	services, _ := json.Marshal(now.Services)
	targets, _ := json.Marshal(now.Targets)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO mesh_relay_peers (pairing_id, aware, services, targets) VALUES ($1::uuid, $2, $3::jsonb, $4::jsonb)
ON CONFLICT (pairing_id) DO UPDATE SET aware = EXCLUDED.aware, services = EXCLUDED.services, targets = EXCLUDED.targets, updated_at = CURRENT_TIMESTAMP`,
		p.ID, now.Aware, string(services), string(targets)); err != nil {
		return false, err
	}
	s.tellOwner(p, before.Targets, now.Targets)
	return true, nil
}

// tellOwner avisa o dono deste no de que um servico seu passou a chegar a mais
// alguem por intermedio de p.
func (s *Relay) tellOwner(p model.Pairing, before, now []protocol.RelayTarget) {
	for _, target := range now {
		if !slices.Contains(before, target) {
			s.Emit("🔁 "+p.PeerName+" repassa um serviço seu", target.Service+" passa a ser usado por "+target.Node+", através de "+p.PeerName+".", true)
		}
	}
}
