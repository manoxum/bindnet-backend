package monitor

import (
	"context"
	"database/sql"
	"time"

	"bindnet/backend/internal/platform/timeline"
)

// HistoryPoint e uma barra do historico. Sem verificacoes no intervalo,
// Checks e 0; AverageLatencyMs so existe quando alguma teve resposta.
type HistoryPoint struct {
	At               time.Time `json:"at"`
	Checks           int64     `json:"checks"`
	Failures         int64     `json:"failures"`
	AverageLatencyMs *int64    `json:"averageLatencyMs"`
	latencySum       int64
}

// TargetHistory junta as barras de um alvo e o resumo da janela.
type TargetHistory struct {
	TargetID         string         `json:"targetId"`
	Checks           int64          `json:"checks"`
	Failures         int64          `json:"failures"`
	AverageLatencyMs *int64         `json:"averageLatencyMs"`
	Points           []HistoryPoint `json:"points"`
}

// recordCheck soma uma verificacao ao intervalo atual do alvo e apaga o que
// passou da retencao. Conta toda a falha, mesmo a isolada que ainda nao
// poe o alvo em baixo. Um alvo apagado entretanto nao ganha linhas.
func recordCheck(ctx context.Context, db *sql.DB, targetID string, failed bool, latency time.Duration, now time.Time) error {
	failures := 0
	if failed {
		failures = 1
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO monitor_check_buckets (target_id, bucket_at, checks, failures, latency_sum_ms)
		SELECT id, $2, 1, $3, $4 FROM monitor_targets WHERE id = $1
		ON CONFLICT (bucket_at, target_id) DO UPDATE SET checks = monitor_check_buckets.checks + 1,
			failures = monitor_check_buckets.failures + EXCLUDED.failures,
			latency_sum_ms = monitor_check_buckets.latency_sum_ms + EXCLUDED.latency_sum_ms`,
		targetID, timeline.BucketStart(now), failures, latency.Milliseconds()); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `DELETE FROM monitor_check_buckets WHERE bucket_at < $1`, timeline.Expired(now))
	return err
}

// loadHistory devolve todos os alvos, cada um com todas as barras da janela.
func loadHistory(ctx context.Context, db *sql.DB, w timeline.Window) ([]TargetHistory, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT t.id, g.at, coalesce(sum(b.checks), 0)::bigint, coalesce(sum(b.failures), 0)::bigint,
			coalesce(sum(b.latency_sum_ms), 0)::bigint
		FROM monitor_targets t
		CROSS JOIN generate_series($1::timestamptz, $2::timestamptz, make_interval(secs => $3)) AS g(at)
		LEFT JOIN monitor_check_buckets b ON b.target_id = t.id
			AND b.bucket_at >= g.at AND b.bucket_at < g.at + make_interval(secs => $3)
		GROUP BY t.created_at, t.id, g.at ORDER BY t.created_at, t.id, g.at`, w.Start, w.Last(), w.StepSeconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	history := []TargetHistory{}
	for rows.Next() {
		var id string
		var p HistoryPoint
		if err := rows.Scan(&id, &p.At, &p.Checks, &p.Failures, &p.latencySum); err != nil {
			return nil, err
		}
		if len(history) == 0 || history[len(history)-1].TargetID != id {
			history = append(history, TargetHistory{TargetID: id, Points: make([]HistoryPoint, 0, w.Points)})
		}
		last := &history[len(history)-1]
		last.Points = append(last.Points, p)
	}
	for i := range history {
		history[i].summarize()
	}
	return history, rows.Err()
}

func (h *TargetHistory) summarize() {
	var latencySum int64
	for i := range h.Points {
		p := &h.Points[i]
		p.AverageLatencyMs = averageLatency(p.latencySum, p.Checks-p.Failures)
		h.Checks += p.Checks
		h.Failures += p.Failures
		latencySum += p.latencySum
	}
	h.AverageLatencyMs = averageLatency(latencySum, h.Checks-h.Failures)
}

func averageLatency(sum, answered int64) *int64 {
	if answered <= 0 {
		return nil
	}
	average := sum / answered
	return &average
}
