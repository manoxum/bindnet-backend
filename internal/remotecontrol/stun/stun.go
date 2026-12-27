// Package stun guarda o servidor STUN que o agente e o app usam na internet
// direta: so diz a cada um o seu endereco e porta publicos. Fica em
// panel_config; vazio desliga, e sem escolha vale o da Cloudflare.
package stun

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"
)

const (
	key = "remote_control_stun"
	// Default e o servidor de quem nunca escolheu.
	Default = "stun.cloudflare.com:3478"
)

var hostName = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]*[A-Za-z0-9])?)*\.?$`)

var errInvalid = errors.New("servidor STUN inválido: use nome:porta, ou deixe vazio para desligar")

// Clean confere «nome:porta» (IPv6 entre parenteses retos); "" desliga.
func Clean(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	host, port, err := net.SplitHostPort(value)
	number, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || portErr != nil || number == 0 || len(host) > 253 || net.ParseIP(host) == nil && !hostName.MatchString(host) {
		return "", errInvalid
	}
	return value, nil
}

// stored e o que vale o que esta gravado: estragado desliga, nao vai para outro.
func stored(value string, err error) (string, error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Default, nil
	case err != nil:
		return "", err
	}
	value, _ = Clean(value)
	return value, nil
}

// Load devolve o servidor em uso ("" = desligado).
func Load(ctx context.Context, db *sql.DB) (string, error) {
	var value string
	err := db.QueryRowContext(ctx, `SELECT value FROM panel_config WHERE key = $1`, key).Scan(&value)
	return stored(value, err)
}

// Save grava a escolha, ja conferida.
func Save(ctx context.Context, db *sql.DB, value string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO panel_config (key, value, updated_at) VALUES ($1, $2, CURRENT_TIMESTAMP)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = CURRENT_TIMESTAMP`, key, value)
	return err
}
