package tracecopies

import (
	"context"
	"log"
	"time"
)

const pruneEvery = 5 * time.Minute

// Run grava as linhas das copias feitas e apaga o que expirou ou nao cabe.
func (s *Service) Run(ctx context.Context) {
	tick := time.NewTicker(pruneEvery)
	defer tick.Stop()
	s.refresh(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case c := <-s.queue:
			if err := s.insert(ctx, c); err != nil {
				log.Printf("[backend] copia temporaria: %v", err)
			} else if err := s.trim(ctx); err != nil {
				log.Printf("[backend] copia temporaria: %v", err)
			}
		case <-tick.C:
			s.refresh(ctx)
		}
	}
}

// refresh rele as escolhas (um restauro ou outra instancia mudam-nas) e limpa.
func (s *Service) refresh(ctx context.Context) {
	settings, err := load(ctx, s.db)
	if err == nil {
		s.use(settings)
		err = s.trim(ctx)
	}
	if err == nil {
		err = s.sweep(ctx)
	}
	if err != nil && ctx.Err() == nil {
		log.Printf("[backend] copia temporaria: %v", err)
	}
}

// trim apaga as expiradas e, passado o total, as mais antigas.
func (s *Service) trim(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `DELETE FROM trace_copies WHERE ref IN (
		SELECT ref FROM (SELECT ref, expires_at, SUM(size_bytes) OVER (ORDER BY created_at DESC, ref) AS held FROM trace_copies) t
		WHERE expires_at <= now() OR held > $1) RETURNING ref`, int64(s.Current().MaxTotalMB)<<20)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var ref string
		if err := rows.Scan(&ref); err != nil {
			return err
		}
		if err := s.blobs.Delete(bucket, ref); err != nil {
			return err
		}
	}
	return rows.Err()
}

// sweep apaga ficheiros sem linha (paragem a meio, base restaurada). So com a
// fila vazia, e quem guarda espera enquanto se compara.
func (s *Service) sweep(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.queue) > 0 {
		return nil
	}
	keys, err := s.blobs.Keys(bucket)
	if err != nil {
		return err
	}
	for _, key := range keys {
		var known bool
		if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM trace_copies WHERE ref = $1)`, key).Scan(&known); err != nil {
			return err
		}
		if !known {
			if err := s.blobs.Delete(bucket, key); err != nil {
				return err
			}
		}
	}
	return nil
}

// Erase apaga todas as copias; o rasto fica.
func (s *Service) Erase(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM trace_copies`); err != nil {
		return err
	}
	return s.sweep(ctx)
}
