package usage

import (
	"context"
	"database/sql"
	"time"
)

// hourlyRetention chega para a maior janela do mapa (12 semanas).
const hourlyRetention = 90 * 24 * time.Hour

// flushHourlyUsage soma o minuto acumulado de todos os dispositivos a hora
// atual. Guarda so o total: o mapa por hora nao diz quem esteve ligado.
func flushHourlyUsage(ctx context.Context, db *sql.DB, deltas map[string]*usageDelta, now time.Time) error {
	if len(deltas) == 0 {
		return nil
	}
	var total usageDelta
	for _, delta := range deltas {
		total.download += delta.download
		total.upload += delta.upload
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO hotspot_hourly_usage (hour, download_bytes, upload_bytes) VALUES ($1, $2, $3)
		ON CONFLICT (hour) DO UPDATE SET
			download_bytes = hotspot_hourly_usage.download_bytes + EXCLUDED.download_bytes,
			upload_bytes = hotspot_hourly_usage.upload_bytes + EXCLUDED.upload_bytes`,
		now.UTC().Truncate(time.Hour), total.download, total.upload); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `DELETE FROM hotspot_hourly_usage WHERE hour < $1`, now.Add(-hourlyRetention))
	return err
}

type hourlyTotal struct {
	hour     time.Time
	download int64
	upload   int64
}

// weekCell e uma hora da semana: 1 = segunda ... 7 = domingo. Os bytes sao a
// media por ocorrencia, para uma semana incompleta nao clarear metade do mapa.
type weekCell struct {
	Weekday       int   `json:"weekday"`
	Hour          int   `json:"hour"`
	DownloadBytes int64 `json:"downloadBytes"`
	UploadBytes   int64 `json:"uploadBytes"`
}

type weeklyUsage struct {
	Since *time.Time `json:"since"`
	Cells []weekCell `json:"cells"`
}

// averageByWeekHour distribui as horas pelas 168 celulas no fuso loc. As
// horas sem linha contam como zero desde a primeira registada (hours vem por
// ordem): antes dela nao havia medicao.
func averageByWeekHour(hours []hourlyTotal, now time.Time, loc *time.Location) weeklyUsage {
	result := weeklyUsage{Cells: make([]weekCell, 7*24)}
	for i := range result.Cells {
		result.Cells[i].Weekday, result.Cells[i].Hour = i/24+1, i%24
	}
	if len(hours) == 0 {
		return result
	}
	result.Since = &hours[0].hour
	occurrences := make([]int64, len(result.Cells))
	for hour := hours[0].hour; !hour.After(now); hour = hour.Add(time.Hour) {
		occurrences[weekHour(hour.In(loc))]++
	}
	for _, h := range hours {
		cell := &result.Cells[weekHour(h.hour.In(loc))]
		cell.DownloadBytes += h.download
		cell.UploadBytes += h.upload
	}
	for i, count := range occurrences {
		if count > 1 {
			result.Cells[i].DownloadBytes /= count
			result.Cells[i].UploadBytes /= count
		}
	}
	return result
}

func weekHour(t time.Time) int { return (int(t.Weekday())+6)%7*24 + t.Hour() }
