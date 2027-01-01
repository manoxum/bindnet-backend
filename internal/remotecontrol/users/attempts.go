package users

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const (
	// MaxFailures: provas erradas seguidas, de um no, antes de ele ter de esperar.
	MaxFailures = 5
	lockFor     = 15 * time.Minute
)

// Attempts sao as tentativas erradas de um no.
type Attempts struct {
	failures int
	Locked   *time.Time // so enquanto o bloqueio durar
}

func (s *Store) attempts(ctx context.Context, node string) (Attempts, error) {
	var a Attempts
	err := s.db.QueryRowContext(ctx, `SELECT failures, CASE WHEN locked_until > CURRENT_TIMESTAMP THEN locked_until END
		FROM mesh_remote_attempts WHERE pairing_id = $1::uuid`, node).Scan(&a.failures, &a.Locked)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return a, err
}

// failed conta mais um erro e diz se foi o que bloqueou.
func (s *Store) failed(ctx context.Context, node string, a Attempts) (bool, error) {
	var until any
	failures, blocked := a.failures+1, a.failures+1 >= MaxFailures
	if blocked {
		failures, until = 0, time.Now().Add(lockFor)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO mesh_remote_attempts (pairing_id, failures, locked_until) VALUES ($1::uuid, $2, $3)
		ON CONFLICT (pairing_id) DO UPDATE SET failures = EXCLUDED.failures, locked_until = EXCLUDED.locked_until`, node, failures, until)
	return blocked, err
}

// ResetAttempts devolve as tentativas a um no e levanta o bloqueio.
func (s *Store) ResetAttempts(ctx context.Context, node string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM mesh_remote_attempts WHERE pairing_id = $1::uuid`, node)
	return err
}

// Locks sao os nos bloqueados agora, e ate quando.
func (s *Store) Locks(ctx context.Context) (map[string]time.Time, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT pairing_id::text, locked_until FROM mesh_remote_attempts WHERE locked_until > CURRENT_TIMESTAMP`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := map[string]time.Time{}
	for rows.Next() {
		var node string
		var until time.Time
		if err := rows.Scan(&node, &until); err != nil {
			return nil, err
		}
		all[node] = until
	}
	return all, rows.Err()
}
