package dnslog

import (
	"context"
	"database/sql"
	"log"
	"time"

	"bindnet/backend/internal/platform/timeline"
)

// RunRollup soma o registo de consultas em intervalos de 5 minutos, para o
// grafico durar mais do que o registo (que o operador pode guardar so por
// uma hora). Le apenas as linhas novas e corre a parte do dns-provider: o
// caminho da resposta DNS nao espera por isto.
func RunRollup(ctx context.Context, db *sql.DB, tick time.Duration) {
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		if err := rollup(ctx, db, time.Now()); err != nil {
			log.Printf("[backend] historico de consultas DNS: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// rollup conta as linhas com id acima do ultimo ja contado. Numa so
// instrucao: ou ficam somadas e marcadas, ou nenhuma das duas.
func rollup(ctx context.Context, db *sql.DB, now time.Time) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var last int64
	if err := db.QueryRowContext(ctx, `SELECT coalesce(max(last_id), 0) FROM dns_query_buckets`).Scan(&last); err != nil {
		return err
	}
	expired := timeline.Expired(now)
	if _, err := db.ExecContext(ctx, `
		INSERT INTO dns_query_buckets (bucket_at, queries, blocked, last_id)
		SELECT date_bin('5 minutes', at, '2000-01-01T00:00:00Z'), count(*), count(*) FILTER (WHERE kind = 'blocked'), max(id)
		FROM dns_query_log WHERE id > $1 AND at >= $2 GROUP BY 1
		ON CONFLICT (bucket_at) DO UPDATE SET queries = dns_query_buckets.queries + EXCLUDED.queries,
			blocked = dns_query_buckets.blocked + EXCLUDED.blocked, last_id = EXCLUDED.last_id`, last, expired); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `DELETE FROM dns_query_buckets WHERE bucket_at < $1`, expired)
	return err
}
