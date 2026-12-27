package history

import (
	"testing"
	"time"
)

func TestSummarizeByOperationDay(t *testing.T) {
	loc := time.FixedZone("UTC+2", 2*3600)
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, loc)
	days := summarize([]result{
		{finishedAt: time.Date(2026, 12, 1, 3, 0, 0, 0, loc), sizeBytes: 1}, // fora da janela
		{finishedAt: time.Date(2026, 12, 25, 23, 30, 0, 0, time.UTC), sizeBytes: 100},
		{finishedAt: time.Date(2026, 12, 27, 3, 0, 0, 0, loc), errText: "webdav: 503", sizeBytes: 120},
		{finishedAt: time.Date(2026, 12, 27, 4, 0, 0, 0, loc), sizeBytes: 130},
	}, now)
	if len(days) != Days || days[0].Day != "2026-12-14" || days[Days-1].Day != "2026-12-27" {
		t.Fatalf("janela inesperada: %s a %s", days[0].Day, days[len(days)-1].Day)
	}
	// 25 as 23:30 UTC ja e dia 26 no fuso de operacao.
	if d := days[Days-2]; d.Runs != 1 || d.Failures != 0 || d.SizeBytes != 100 {
		t.Errorf("dia 26 = %+v", d)
	}
	if d := days[Days-3]; d.Runs != 0 || d.LastRunAt != nil {
		t.Errorf("dia 25 devia estar vazio: %+v", d)
	}
	today := days[Days-1]
	if today.Runs != 2 || today.Failures != 1 || today.LastError != "webdav: 503" || today.SizeBytes != 130 || today.LastRunAt.Hour() != 4 {
		t.Errorf("hoje = %+v", today)
	}
}
