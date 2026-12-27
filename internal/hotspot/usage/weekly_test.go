package usage

import (
	"testing"
	"time"
)

func cellAt(t *testing.T, usage weeklyUsage, weekday, hour int) weekCell {
	t.Helper()
	cell := usage.Cells[(weekday-1)*24+hour]
	if cell.Weekday != weekday || cell.Hour != hour {
		t.Fatalf("celula fora do sitio: %+v", cell)
	}
	return cell
}

func TestAverageByWeekHour(t *testing.T) {
	// Segunda, 7 de dezembro de 2026, 10:00 UTC, e as duas segundas seguintes.
	monday := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	hours := []hourlyTotal{
		{hour: monday, download: 300, upload: 30},
		{hour: monday.AddDate(0, 0, 7), download: 600, upload: 60},
		{hour: monday.AddDate(0, 0, 13), download: 50}, // domingo
	}
	usage := averageByWeekHour(hours, monday.AddDate(0, 0, 14).Add(20*time.Minute), time.UTC)
	if len(usage.Cells) != 168 || usage.Since == nil || !usage.Since.Equal(monday) {
		t.Fatalf("resumo inesperado: %d celulas desde %v", len(usage.Cells), usage.Since)
	}
	// Tres segundas as 10h, a ultima sem consumo: conta como zero.
	if cell := cellAt(t, usage, 1, 10); cell.DownloadBytes != 300 || cell.UploadBytes != 30 {
		t.Errorf("segunda 10h = %+v", cell)
	}
	if cell := cellAt(t, usage, 7, 10); cell.DownloadBytes != 25 {
		t.Errorf("domingo 10h = %+v (dois domingos, um deles sem consumo)", cell)
	}
}

func TestAverageByWeekHourUsesOperationTimezone(t *testing.T) {
	sunday := time.Date(2026, 12, 6, 23, 0, 0, 0, time.UTC)
	usage := averageByWeekHour([]hourlyTotal{{hour: sunday, download: 10}}, sunday, time.FixedZone("UTC+2", 2*3600))
	if cell := cellAt(t, usage, 1, 1); cell.DownloadBytes != 10 {
		t.Fatalf("domingo 23h UTC e segunda 1h em UTC+2: %+v", cell)
	}
}

func TestAverageByWeekHourWithoutData(t *testing.T) {
	usage := averageByWeekHour(nil, time.Now(), time.UTC)
	if usage.Since != nil || len(usage.Cells) != 168 {
		t.Fatalf("sem dados o mapa vem vazio mas completo: %+v", usage)
	}
}
