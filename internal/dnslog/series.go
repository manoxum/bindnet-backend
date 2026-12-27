package dnslog

import (
	"context"
	"database/sql"
	"time"

	"bindnet/backend/internal/platform/timeline"
)

// SeriesPoint e um intervalo do grafico, identificado pelo seu inicio.
type SeriesPoint struct {
	At      time.Time `json:"at"`
	Queries int64     `json:"queries"`
	Blocked int64     `json:"blocked"`
}

// Series sao as consultas ao longo do tempo. Collecting diz se o registo
// esta ligado: desligado, o dns-provider nao conta nada e os intervalos
// ficam a zero.
type Series struct {
	Collecting  bool          `json:"collecting"`
	StepSeconds int           `json:"stepSeconds"`
	Queries     int64         `json:"queries"`
	Blocked     int64         `json:"blocked"`
	Points      []SeriesPoint `json:"points"`
}

func loadSeries(ctx context.Context, db *sql.DB, w timeline.Window) (Series, error) {
	series := Series{StepSeconds: w.StepSeconds(), Points: make([]SeriesPoint, 0, w.Points)}
	cfg, err := loadConfig(ctx, db)
	if err != nil {
		return series, err
	}
	series.Collecting = cfg.Enabled
	rows, err := db.QueryContext(ctx, `
		SELECT g.at, coalesce(sum(b.queries), 0)::bigint, coalesce(sum(b.blocked), 0)::bigint
		FROM generate_series($1::timestamptz, $2::timestamptz, make_interval(secs => $3)) AS g(at)
		LEFT JOIN dns_query_buckets b ON b.bucket_at >= g.at AND b.bucket_at < g.at + make_interval(secs => $3)
		GROUP BY g.at ORDER BY g.at`, w.Start, w.Last(), w.StepSeconds())
	if err != nil {
		return series, err
	}
	defer rows.Close()
	for rows.Next() {
		var p SeriesPoint
		if err := rows.Scan(&p.At, &p.Queries, &p.Blocked); err != nil {
			return series, err
		}
		series.Queries += p.Queries
		series.Blocked += p.Blocked
		series.Points = append(series.Points, p)
	}
	return series, rows.Err()
}
