package handover

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const (
	retention = 90 * 24 * time.Hour
	// maxPerHour chega para a copia diaria e algumas tentativas, e nao deixa um
	// token roubado ocupar o servidor a cifrar copias.
	maxPerHour = 6
)

const copyColumns = `id::text, created_at, finished_at, status, size_bytes, destinations, next_run_at`

func scanCopy(row *sql.Row) (*Copy, error) {
	var c Copy
	err := row.Scan(&c.ID, &c.CreatedAt, &c.FinishedAt, &c.Status, &c.SizeBytes, &c.Destinations, &c.NextRunAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &c, err
}

// activeTokens sao os tokens com permissao de copia que ainda servem.
const activeTokens = `backup_allowed_at IS NOT NULL AND revoked_at IS NULL AND expires_at > CURRENT_TIMESTAMP`

// allowed diz se o token pode pedir copias.
func (s *Service) allowed(ctx context.Context, tokenID string) (bool, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM integration_tokens WHERE id::text = $1 AND `+activeTokens, tokenID).Scan(&count)
	return count > 0, err
}

// grant devolve a permissao mais recente ainda valida (nil = nenhuma).
func (s *Service) grant(ctx context.Context) (name string, since *time.Time, err error) {
	var at time.Time
	err = s.db.QueryRowContext(ctx, `SELECT name, backup_allowed_at FROM integration_tokens WHERE `+activeTokens+` ORDER BY backup_allowed_at DESC LIMIT 1`).Scan(&name, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, err
	}
	return name, &at, nil
}

func (s *Service) recentCount(ctx context.Context, tokenID string) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM backup_handovers WHERE token_id = $1 AND created_at > $2`, tokenID, s.now().Add(-time.Hour)).Scan(&count)
	return count, err
}

func (s *Service) insert(ctx context.Context, tokenID, sum string, size int) (string, error) {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM backup_handovers WHERE created_at < $1`, s.now().Add(-retention)); err != nil {
		return "", err
	}
	var id string
	err := s.db.QueryRowContext(ctx, `INSERT INTO backup_handovers (token_id, sha256, size_bytes, created_at) VALUES ($1, $2, $3, $4) RETURNING id::text`,
		tokenID, sum, size, s.now()).Scan(&id)
	return id, err
}

// finish grava o que a aplicacao fez com a copia. So quem a pediu, uma vez e com
// a mesma soma: assim uma copia trocada pelo caminho nunca conta como guardada.
func (s *Service) finish(ctx context.Context, tokenID, id string, r result) (bool, error) {
	updated, err := s.db.ExecContext(ctx, `
		UPDATE backup_handovers SET status = $1, destinations = $2, next_run_at = $3, finished_at = $4
		WHERE id::text = $5 AND token_id = $6 AND status = 'delivered' AND ($1 = 'failed' OR sha256 = $7)`,
		r.Status, r.Destinations, r.NextRunAt, s.now(), id, tokenID, r.SHA256)
	if err != nil {
		return false, err
	}
	count, err := updated.RowsAffected()
	return count == 1, err
}

// Status le a permissao e as ultimas copias e decide quem as faz.
func (s *Service) Status(ctx context.Context) (Status, error) {
	name, since, err := s.grant(ctx)
	if err != nil {
		return Status{}, err
	}
	last, err := scanCopy(s.db.QueryRowContext(ctx, `SELECT `+copyColumns+` FROM backup_handovers ORDER BY created_at DESC LIMIT 1`))
	if err != nil {
		return Status{}, err
	}
	stored, err := scanCopy(s.db.QueryRowContext(ctx, `SELECT `+copyColumns+` FROM backup_handovers WHERE status = 'stored' ORDER BY created_at DESC LIMIT 1`))
	if err != nil {
		return Status{}, err
	}
	status := evaluate(since, last, stored, s.now())
	status.AppName = name
	return status, nil
}
