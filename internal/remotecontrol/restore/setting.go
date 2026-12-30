// Package restore guarda, por no, se este computador repoe o que estava aberto com ele
// quando volta a ficar perto. Quem o faz e o agente, que sabe o que abriu.
package restore

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
)

// prefix guarda cada escolha em panel_config, seguido do id do emparelhamento.
const prefix = "remote_control_restore:"

var nodeID = regexp.MustCompile(`^[0-9a-fA-F-]{36}$`)

// On diz se esta ligado neste no; sem escolha feita, esta desligado.
func On(ctx context.Context, db *sql.DB, id string) (bool, error) {
	var text string
	err := db.QueryRowContext(ctx, `SELECT value FROM panel_config WHERE key = $1`, prefix+id).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && text == "on", err
}

// Enabled sao os nos com «Repor a sessao» ligado.
func Enabled(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT key FROM panel_config WHERE key LIKE $1 AND value = 'on'`, prefix+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string]bool{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		found[key[len(prefix):]] = true
	}
	return found, rows.Err()
}

// Set grava a escolha de um no.
func Set(ctx context.Context, db *sql.DB, id string, on bool) error {
	if !nodeID.MatchString(id) {
		return errors.New("nó inválido")
	}
	text := "off"
	if on {
		text = "on"
	}
	_, err := db.ExecContext(ctx, `INSERT INTO panel_config (key, value, updated_at) VALUES ($1, $2, CURRENT_TIMESTAMP)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = CURRENT_TIMESTAMP`, prefix+id, text)
	return err
}
