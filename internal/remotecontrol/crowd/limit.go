// Package crowd guarda quantas pessoas podem ver e controlar este computador ao
// mesmo tempo. Quem o faz cumprir e o agente, que sabe quem la esta.
package crowd

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

// key guarda o limite em panel_config.
const key = "remote_control_max_guests"

const (
	// Default: chega para uma equipa pequena; cada pessoa recebe a imagem inteira
	// pela rede, mesmo com uma so codificacao.
	Default = 4
	most    = 32
)

// ErrInvalid: um limite que nao faz sentido.
var ErrInvalid = errors.New("escolha de 1 a 32 pessoas, ou 0 para não haver limite")

// Limit le o maximo de pessoas; 0 = sem limite.
func Limit(ctx context.Context, db *sql.DB) (int, error) {
	var text string
	err := db.QueryRowContext(ctx, `SELECT value FROM panel_config WHERE key = $1`, key).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return Default, nil
	}
	if err != nil {
		return Default, err
	}
	return parse(text), nil
}

// parse nunca deixa um valor estragado abrir a porta a toda a gente.
func parse(text string) int {
	limit, err := strconv.Atoi(text)
	if err != nil || !valid(limit) {
		return Default
	}
	return limit
}

func valid(limit int) bool { return limit >= 0 && limit <= most }

// SetLimit grava-o.
func SetLimit(ctx context.Context, db *sql.DB, limit int) error {
	if !valid(limit) {
		return ErrInvalid
	}
	_, err := db.ExecContext(ctx, `INSERT INTO panel_config (key, value, updated_at) VALUES ($1, $2, CURRENT_TIMESTAMP)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = CURRENT_TIMESTAMP`, key, strconv.Itoa(limit))
	return err
}
