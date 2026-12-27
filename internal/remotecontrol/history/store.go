package history

import (
	"context"
	"encoding/json"
	"log"
	"strings"
	"time"
)

const (
	// KeepDays e a retencao; keepRows limita o tamanho mesmo com muito uso.
	KeepDays = 90
	keepRows = 2000
	// listed e o maximo que uma pagina mostra.
	listed = 200
)

// Run retoma as sessoes que ficaram abertas e grava o que for mudando.
func (l *Ledger) Run(ctx context.Context, interval time.Duration) {
	var pruned time.Time
	for {
		err := l.Flush(ctx, time.Now())
		if err == nil && time.Since(pruned) > time.Hour {
			pruned, err = time.Now(), l.prune(ctx, time.Now())
		}
		if err != nil && ctx.Err() == nil {
			log.Printf("[backend] historico de sessoes: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// load traz as sessoes sem fim: as que o servidor deixou ao parar.
func (l *Ledger) load(ctx context.Context) error {
	l.mu.Lock()
	loaded := l.loaded
	l.mu.Unlock()
	if loaded {
		return nil
	}
	left, err := l.query(ctx, `ended_at IS NULL ORDER BY started_at`)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loaded = true
	for i := range left {
		s, at := &left[i], slot{left[i].Pairing, left[i].Kind, left[i].Direction}
		current := l.open[at]
		switch {
		case current == nil:
			l.open[at] = s
		case current.StartedAt.Sub(s.LastSeen) <= Grace:
			// O agente falou antes de se ler a base: e a mesma sessao.
			delete(l.waiting, current.ID)
			current.resume(*s)
			l.save(current, current.LastSeen)
		default:
			s.finish()
			l.waiting[s.ID] = s.copied()
		}
	}
	return nil
}

// Flush grava o que esta a espera. O que falhar fica para a proxima.
func (l *Ledger) Flush(ctx context.Context, now time.Time) error {
	l.writing.Lock()
	defer l.writing.Unlock()
	if err := l.load(ctx); err != nil {
		return err
	}
	l.expire(now)
	l.mu.Lock()
	batch := l.waiting
	l.waiting = map[string]Session{}
	l.mu.Unlock()
	var failure error
	for id, s := range batch {
		if failure == nil {
			failure = l.write(ctx, s)
		}
		if failure != nil {
			l.mu.Lock()
			if _, newer := l.waiting[id]; !newer {
				l.waiting[id] = s
			}
			l.mu.Unlock()
		}
	}
	return failure
}

func (l *Ledger) write(ctx context.Context, s Session) error {
	channels, err := json.Marshal(s.Channels)
	if err != nil {
		return err
	}
	// O nome fica copiado: o no pode ser removido depois. Um id que nao seja de um
	// emparelhamento nao grava nada.
	_, err = l.db.ExecContext(ctx, `INSERT INTO mesh_session_history
		(id, pairing_id, peer_name, mobile, kind, direction, uses, channels, started_at, last_seen_at, ended_at, approximate)
		SELECT $1::uuid, p.id, p.peer_name, p.mobile, $3, $4, $5, $6::jsonb, $7, $8, $9, $10 FROM mesh_pairings p WHERE p.id::text = $2
		ON CONFLICT (id) DO UPDATE SET uses = EXCLUDED.uses, channels = EXCLUDED.channels, last_seen_at = EXCLUDED.last_seen_at,
			ended_at = EXCLUDED.ended_at, approximate = EXCLUDED.approximate`,
		s.ID, s.Pairing, s.Kind, s.Direction, strings.Join(s.Uses, ","), string(channels), s.StartedAt, s.LastSeen, s.EndedAt, s.Approximate)
	if err == nil && s.EndedAt != nil {
		// Se o no foi removido entretanto, a linha que ja existe tem de fechar na mesma.
		_, err = l.db.ExecContext(ctx, `UPDATE mesh_session_history SET last_seen_at = $2, ended_at = $3, approximate = $4
			WHERE id = $1::uuid AND ended_at IS NULL`, s.ID, s.LastSeen, s.EndedAt, s.Approximate)
	}
	return err
}

func (l *Ledger) prune(ctx context.Context, now time.Time) error {
	_, err := l.db.ExecContext(ctx, `DELETE FROM mesh_session_history WHERE ended_at IS NOT NULL AND (ended_at < $1
		OR id IN (SELECT id FROM mesh_session_history ORDER BY started_at DESC OFFSET $2))`, now.AddDate(0, 0, -KeepDays), keepRows)
	return err
}

func (l *Ledger) query(ctx context.Context, where string, args ...any) ([]Session, error) {
	rows, err := l.db.QueryContext(ctx, `SELECT id::text, pairing_id::text, peer_name, mobile, kind, direction, uses, channels::text,
		started_at, last_seen_at, ended_at, approximate FROM mesh_session_history WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []Session{}
	for rows.Next() {
		var s Session
		var uses, channels string
		if err := rows.Scan(&s.ID, &s.Pairing, &s.Name, &s.Mobile, &s.Kind, &s.Direction, &uses, &channels,
			&s.StartedAt, &s.LastSeen, &s.EndedAt, &s.Approximate); err != nil {
			return nil, err
		}
		s.Uses, s.Channels = strings.FieldsFunc(uses, func(r rune) bool { return r == ',' }), []Channel{}
		if err := json.Unmarshal([]byte(channels), &s.Channels); err != nil {
			return nil, err
		}
		found = append(found, s)
	}
	return found, rows.Err()
}
