package trace

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strconv"
	"time"
)

const (
	// DefaultDays e a retencao por omissao; o minimo impede que encurta-la
	// sirva para apagar o que se acabou de fazer.
	DefaultDays = 180
	MinDays     = 30
	MaxDays     = 3650
	daysKey     = "TRACE_KEEP_DAYS"
)

var ErrDays = fmt.Errorf("a retencao tem de ficar entre %d e %d dias", MinDays, MaxDays)

// KeepDays le a retencao; um valor ausente ou estragado vale a omissao.
func (l *Ledger) KeepDays(ctx context.Context) (int, error) {
	var value string
	err := l.db.QueryRowContext(ctx, `SELECT value FROM panel_config WHERE key = $1`, daysKey).Scan(&value)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if days, err := strconv.Atoi(value); err == nil && days >= MinDays && days <= MaxDays {
		return days, nil
	}
	return DefaultDays, nil
}

func (l *Ledger) SetKeepDays(ctx context.Context, days int) error {
	if days < MinDays || days > MaxDays {
		return ErrDays
	}
	_, err := l.db.ExecContext(ctx, `INSERT INTO panel_config (key, value, updated_at) VALUES ($1, $2, CURRENT_TIMESTAMP)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = CURRENT_TIMESTAMP`, daysKey, strconv.Itoa(days))
	return err
}

// Prune apaga o que passou do prazo e deixa uma linha a dize-lo.
func (l *Ledger) Prune(ctx context.Context, now time.Time) (int64, error) {
	days, err := l.KeepDays(ctx)
	if err != nil {
		return 0, err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	// Vale so nesta transacao: e o que o gatilho da tabela exige para apagar.
	if _, err := tx.ExecContext(ctx, `SELECT set_config('bindnet.trace_prune', 'on', true)`); err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM mesh_trace WHERE recorded_at < $1`, now.AddDate(0, 0, -days))
	if err != nil {
		return 0, err
	}
	removed, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil || removed == 0 {
		return 0, err
	}
	return removed, l.Record(ctx, Event{Source: "backend", Channel: "trace", Action: "pruned", Direction: Local, Result: "ok",
		Items: int(removed), Details: map[string]any{"keepDays": days}})
}

// Run limpa de hora a hora.
func (l *Ledger) Run(ctx context.Context) {
	for {
		if _, err := l.Prune(ctx, time.Now()); err != nil && ctx.Err() == nil {
			log.Printf("[backend] rasto: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}
