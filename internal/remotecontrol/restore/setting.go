// Package restore guarda se este computador repõe o que estava aberto com os
// outros quando voltam a ligar-se. Quem o faz e o agente, que sabe o que abriu.
package restore

import (
	"context"
	"database/sql"
	"errors"
)

// key guarda a escolha em panel_config.
const key = "remote_control_restore"

// On diz se esta ligado; sem escolha feita, esta desligado.
func On(ctx context.Context, db *sql.DB) (bool, error) {
	var text string
	err := db.QueryRowContext(ctx, `SELECT value FROM panel_config WHERE key = $1`, key).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && text == "on", err
}

// Set grava-o.
func Set(ctx context.Context, db *sql.DB, on bool) error {
	text := "off"
	if on {
		text = "on"
	}
	_, err := db.ExecContext(ctx, `INSERT INTO panel_config (key, value, updated_at) VALUES ($1, $2, CURRENT_TIMESTAMP)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = CURRENT_TIMESTAMP`, key, text)
	return err
}
