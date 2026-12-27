package handover

import (
	"testing"
	"time"
)

func TestEvaluateDeadlines(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	at := func(hours int) *time.Time { v := now.Add(time.Duration(hours) * time.Hour); return &v }
	for name, tc := range map[string]struct {
		allowed         *time.Time
		stored          *Copy
		active, overdue bool
	}{
		"sem permissao":                  {nil, &Copy{CreatedAt: *at(-1)}, false, false},
		"acabada de dar":                 {at(-1), nil, false, false},
		"dada ha muito sem copia":        {at(-49), nil, false, true},
		"copia de ontem":                 {at(-900), &Copy{CreatedAt: *at(-24)}, true, false},
		"copia velha":                    {at(-900), &Copy{CreatedAt: *at(-49)}, false, true},
		"regra semanal":                  {at(-900), &Copy{CreatedAt: *at(-100), NextRunAt: at(68)}, true, false},
		"proxima copia longe de mais":    {at(-9000), &Copy{CreatedAt: *at(-36 * 24), NextRunAt: at(9000)}, false, true},
		"proxima copia passou ha um dia": {at(-900), &Copy{CreatedAt: *at(-200), NextRunAt: at(-25)}, false, true},
	} {
		got := evaluate(tc.allowed, nil, tc.stored, now)
		if got.Active != tc.active || got.Overdue != tc.overdue {
			t.Errorf("%s: active=%v overdue=%v", name, got.Active, got.Overdue)
		}
	}
}
