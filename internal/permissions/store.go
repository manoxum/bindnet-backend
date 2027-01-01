package permissions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"sync"
)

// separate sao as folhas com tabela propria: la se continuam a guardar, para quem ja as le.
func separate() map[string]string {
	found := map[string]string{}
	var walk func([]Item)
	walk = func(items []Item) {
		for _, item := range items {
			if item.table != "" {
				found[item.Key] = item.table
			}
			walk(item.Items)
		}
	}
	walk(catalog)
	return found
}

// saving protege ler-juntar-gravar.
var saving sync.Mutex

// queryer e a base ou uma transacao.
type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func own(ctx context.Context, db queryer, id string) (Choices, error) {
	var raw []byte
	chosen := Choices{}
	err := db.QueryRowContext(ctx, `SELECT choices FROM mesh_permissions WHERE pairing_id = $1::uuid`, id).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return chosen, nil
	}
	if err == nil {
		err = json.Unmarshal(raw, &chosen)
	}
	return chosen, err
}

// Load le o que se escolheu para um no.
func Load(ctx context.Context, db *sql.DB, id string) (Choices, error) {
	chosen, err := own(ctx, db, id)
	if err != nil {
		return nil, err
	}
	for key, table := range separate() {
		var allowed bool
		err := db.QueryRowContext(ctx, `SELECT allowed FROM `+table+` WHERE pairing_id = $1::uuid`, id).Scan(&allowed)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if allowed {
			chosen[key] = On
		}
	}
	return chosen, nil
}

// All le o que se escolheu para todos os nos, sem as folhas com tabela propria.
func All(ctx context.Context, db *sql.DB) (map[string]Choices, error) {
	rows, err := db.QueryContext(ctx, `SELECT pairing_id::text, choices FROM mesh_permissions`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := map[string]Choices{}
	for rows.Next() {
		var id string
		var raw []byte
		chosen := Choices{}
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &chosen); err != nil {
			return nil, err
		}
		all[id] = chosen
	}
	return all, rows.Err()
}

// Save junta as mudancas ao que estava escolhido, todas ou nenhuma.
func Save(ctx context.Context, db *sql.DB, id string, mobile bool, changes Choices) error {
	saving.Lock()
	defer saving.Unlock()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	before, err := own(ctx, tx, id)
	if err != nil {
		return err
	}
	next, err := Apply(mobile, before, changes)
	if err != nil {
		return err
	}
	for key, table := range separate() {
		delete(next, key)
		value, asked := changes[key]
		if !asked {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO `+table+` (pairing_id, allowed, updated_at) VALUES ($1::uuid, $2, CURRENT_TIMESTAMP)
			ON CONFLICT (pairing_id) DO UPDATE SET allowed = EXCLUDED.allowed, updated_at = CURRENT_TIMESTAMP`, id, value == On); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO mesh_permissions (pairing_id, choices, updated_at) VALUES ($1::uuid, $2::jsonb, CURRENT_TIMESTAMP)
		ON CONFLICT (pairing_id) DO UPDATE SET choices = EXCLUDED.choices, updated_at = CURRENT_TIMESTAMP`, id, string(raw)); err != nil {
		return err
	}
	return tx.Commit()
}

// Allowed diz se o acordo deixa. Com a base a falhar, nao deixa.
func Allowed(ctx context.Context, db *sql.DB, id string, mobile bool, key string) bool {
	chosen, err := own(ctx, db, id)
	if err != nil {
		log.Printf("[backend] permissoes: %v", err)
		return false
	}
	return Level(mobile, chosen, key) != Off
}
