package timeline

import (
	"testing"
	"time"
)

func TestParseEndsAtCurrentStep(t *testing.T) {
	now := time.Date(2026, 12, 27, 13, 47, 12, 0, time.UTC)
	cases := map[string]struct{ start, last time.Time }{
		"1h":  {time.Date(2026, 12, 27, 12, 50, 0, 0, time.UTC), time.Date(2026, 12, 27, 13, 45, 0, 0, time.UTC)},
		"24h": {time.Date(2026, 12, 26, 14, 0, 0, 0, time.UTC), time.Date(2026, 12, 27, 13, 30, 0, 0, time.UTC)},
		"7d":  {time.Date(2026, 12, 20, 15, 0, 0, 0, time.UTC), time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)},
	}
	for name, want := range cases {
		w, ok := Parse(name, now)
		if !ok || !w.Start.Equal(want.start) || !w.Last().Equal(want.last) {
			t.Errorf("%s: de %s a %s", name, w.Start, w.Last())
		}
		if w.Start.Before(Expired(now)) {
			t.Errorf("%s: a janela passa da retencao", name)
		}
	}
	if w, ok := Parse("", now); !ok || w.Points != 48 {
		t.Error("sem parametro devia valer 24h")
	}
	if _, ok := Parse("30d", now); ok {
		t.Error("janela desconhecida tem de ser recusada")
	}
}
