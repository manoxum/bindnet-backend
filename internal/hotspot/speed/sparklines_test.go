package speed

import (
	"testing"
	"time"
)

func TestSparklinesAverageRecentSamples(t *testing.T) {
	store := NewHistoryStore()
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	begin := now.Add(-20 * time.Minute)
	for i := 0; i <= 20*60; i++ {
		at := begin.Add(time.Duration(i) * time.Second)
		store.Record(GlobalKey, 1, 1, at)
		store.Record("bb:bb", 1000, 100, at)
		if i < 60 {
			store.Record("aa:aa", 500, 50, at) // saiu ha mais de dez minutos
		}
	}
	lines := store.sparklines(now)
	if len(lines) != 1 || lines[0].MAC != "bb:bb" || len(lines[0].Points) != sparklinePoints {
		t.Fatalf("so o dispositivo com amostras na janela devia aparecer: %+v", lines)
	}
	for i, p := range lines[0].Points {
		if p.DownloadBps != 1000 || p.UploadBps != 100 {
			t.Fatalf("ponto %d = %+v", i, p)
		}
	}
}

func TestSparklinesLeaveGapsAtZero(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	points := averageSamples([]speedSample{{At: now, DownloadBps: 40}, {At: now.Add(-time.Second), DownloadBps: 20}}, now.Add(-sparklineWindow), sparklineWindow/sparklinePoints)
	if points[sparklinePoints-1].DownloadBps != 30 || points[0].DownloadBps != 0 {
		t.Fatalf("pontos = %+v", points)
	}
}
