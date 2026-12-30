package tracecopies

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"time"
)

// Copy e uma copia guardada.
type Copy struct {
	Ref       string    `json:"ref"`
	Name      string    `json:"name"`
	Size      int64     `json:"sizeBytes"`
	Direction string    `json:"direction"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}

const columns = `ref, name, size_bytes, direction, created_at, expires_at`

var ErrGone = errors.New("essa copia ja nao existe")

func scan(row interface{ Scan(...any) error }) (Copy, error) {
	var c Copy
	err := row.Scan(&c.Ref, &c.Name, &c.Size, &c.Direction, &c.CreatedAt, &c.ExpiresAt)
	return c, err
}

func (s *Service) insert(ctx context.Context, c Copy) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO trace_copies (`+columns+`) VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (ref) DO NOTHING`,
		c.Ref, c.Name, c.Size, c.Direction, c.CreatedAt, c.ExpiresAt)
	return err
}

// List devolve as copias por expirar, da mais recente para tras.
func (s *Service) List(ctx context.Context) ([]Copy, int64, error) {
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(size_bytes), 0) FROM trace_copies`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+columns+` FROM trace_copies WHERE expires_at > now() ORDER BY created_at DESC LIMIT 500`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	found := []Copy{}
	for rows.Next() {
		c, err := scan(rows)
		if err != nil {
			return nil, 0, err
		}
		found = append(found, c)
	}
	return found, total, rows.Err()
}

// Open abre uma copia por expirar; a referencia so se usa depois de achada na base.
func (s *Service) Open(ctx context.Context, ref string) (Copy, *os.File, error) {
	c, err := scan(s.db.QueryRowContext(ctx, `SELECT `+columns+` FROM trace_copies WHERE ref = $1 AND expires_at > now()`, ref))
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil, ErrGone
	}
	if err != nil {
		return c, nil, err
	}
	file, err := s.blobs.Open(bucket, c.Ref)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil, ErrGone
	}
	return c, file, err
}
