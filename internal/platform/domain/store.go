package domain

import (
	"context"
	"database/sql"
	"errors"
)

// Load le o dominio gravado; vazio numa instalacao ainda por configurar.
func Load(ctx context.Context, db *sql.DB) (string, error) {
	var value string
	err := db.QueryRowContext(ctx, `SELECT value FROM dns_config WHERE key = $1`, Key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}

// Save grava o dominio escolhido e, se for o primeiro, as zonas locais dele.
func Save(ctx context.Context, db *sql.DB, value string) error {
	previous, err := Load(ctx, db)
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	const upsert = `INSERT INTO dns_config (key, value, updated_at) VALUES ($1, $2, CURRENT_TIMESTAMP)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = CURRENT_TIMESTAMP`
	if _, err := tx.ExecContext(ctx, upsert, Key, value); err != nil {
		return err
	}
	// Zonas que o operador ja tenha escolhido ficam como estao.
	if _, err := tx.ExecContext(ctx, `INSERT INTO dns_config (key, value, updated_at) VALUES ('DNS_LOCAL_TLDS', $1, CURRENT_TIMESTAMP)
		ON CONFLICT (key) DO NOTHING`, LocalTLDs(value)); err != nil {
		return err
	}
	// Uma tentativa anterior que ficou a meio deixou as zonas de outro dominio.
	if previous != "" && previous != value {
		if _, err := tx.ExecContext(ctx, `UPDATE dns_config SET value = $1 WHERE key = 'DNS_LOCAL_TLDS' AND value = $2`,
			LocalTLDs(value), LocalTLDs(previous)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LocalTLDs sao as zonas locais por omissao de um dominio base.
func LocalTLDs(value string) string {
	if value == "local" || value == "test" || value == "example" {
		return "local,test,example"
	}
	return value + ",local,test,example"
}
