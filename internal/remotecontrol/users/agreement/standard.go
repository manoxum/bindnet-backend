package agreement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"bindnet/backend/internal/permissions"
)

// standardKey guarda no panel_config o que o acordo padrao tem de diferente do catalogo.
const standardKey = "remote_standard_agreement"

// Standard e o acordo padrao deste computador. Um valor ilegivel e um erro, nunca «vale tudo».
func Standard(ctx context.Context, db *sql.DB) (Choices, error) {
	var raw string
	err := db.QueryRowContext(ctx, `SELECT value FROM panel_config WHERE key = $1`, standardKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return defaults(), nil
	}
	if err != nil {
		return nil, err
	}
	var chosen Choices
	if err := json.Unmarshal([]byte(raw), &chosen); err != nil {
		return nil, err
	}
	return chosen.Over(defaults()), nil
}

// SaveStandard muda o acordo padrao; quem o segue passa logo a te-lo.
func SaveStandard(ctx context.Context, db *sql.DB, changes Choices) error {
	if err := changes.Validate(); err != nil {
		return err
	}
	now, err := Standard(ctx, db)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(changes.Over(now).Beyond(defaults()))
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO panel_config (key, value, updated_at) VALUES ($1, $2, CURRENT_TIMESTAMP)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = CURRENT_TIMESTAMP`, standardKey, string(raw))
	return err
}

// Tree e o catalogo com estes valores, pronto a desenhar.
func Tree(values Choices) []permissions.Item {
	groups := make([]permissions.Item, 0, len(catalog))
	for _, group := range catalog {
		items := make([]permissions.Item, len(group.Items))
		copy(items, group.Items)
		for i := range items {
			items[i].Value = values[items[i].Key]
		}
		group.Items = items
		groups = append(groups, group)
	}
	return groups
}
