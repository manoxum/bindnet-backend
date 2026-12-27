// Package history guarda o resultado de cada copia de seguranca e resume-o
// por dia para o painel.
package history

import (
	"context"
	"database/sql"
	"time"
)

const (
	retention = 90 * 24 * time.Hour
	// Days e quantos dias o painel mostra.
	Days = 14
)

type result struct {
	finishedAt time.Time
	errText    string
	sizeBytes  int64
}

// Day resume as copias de um dia (fuso de operacao). Runs 0 = nenhuma.
// LastError vem da ultima falha do dia e SizeBytes da ultima copia feita.
type Day struct {
	Day       string     `json:"day"`
	Runs      int        `json:"runs"`
	Failures  int        `json:"failures"`
	LastRunAt *time.Time `json:"lastRunAt"`
	LastError string     `json:"lastError"`
	SizeBytes int64      `json:"sizeBytes"`
}

// Record guarda o resultado (errText vazio = correu bem) e apaga o que
// passou da retencao.
func Record(ctx context.Context, db *sql.DB, errText string, sizeBytes int, now time.Time) error {
	if _, err := db.ExecContext(ctx, `INSERT INTO backup_results (finished_at, error, size_bytes) VALUES ($1, $2, $3)`,
		now, errText, sizeBytes); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `DELETE FROM backup_results WHERE finished_at < $1`, now.Add(-retention))
	return err
}

// Load devolve os ultimos Days dias, do mais antigo para hoje.
func Load(ctx context.Context, db *sql.DB, now time.Time) ([]Day, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT finished_at, error, size_bytes FROM backup_results WHERE finished_at > $1 ORDER BY finished_at`,
		now.AddDate(0, 0, -Days))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var results []result
	for rows.Next() {
		var r result
		if err := rows.Scan(&r.finishedAt, &r.errText, &r.sizeBytes); err != nil {
			return nil, err
		}
		results = append(results, r)
	}
	return summarize(results, now), rows.Err()
}

// summarize distribui os resultados (por ordem de data) pelos dias, no fuso de now.
func summarize(results []result, now time.Time) []Day {
	days := make([]Day, Days)
	index := make(map[string]*Day, Days)
	for i := range days {
		days[i].Day = now.AddDate(0, 0, i-Days+1).Format(time.DateOnly)
		index[days[i].Day] = &days[i]
	}
	for _, r := range results {
		day := index[r.finishedAt.In(now.Location()).Format(time.DateOnly)]
		if day == nil {
			continue
		}
		day.Runs++
		day.LastRunAt = &r.finishedAt
		if r.errText != "" {
			day.Failures++
			day.LastError = r.errText
		}
		if r.sizeBytes > 0 {
			day.SizeBytes = r.sizeBytes
		}
	}
	return days
}
