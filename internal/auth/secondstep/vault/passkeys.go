package vault

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

// Passkey e uma chave de acesso registada. So a parte publica esta aqui: a
// privada nunca sai do aparelho da pessoa.
type Passkey struct {
	ID         string
	Name       string
	UserHandle []byte
	Credential webauthn.Credential
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

func (v Vault) passkeys(ctx context.Context) ([]Passkey, error) {
	rows, err := v.DB.QueryContext(ctx, `
		SELECT id, name, user_handle, credential, created_at, last_used_at
		FROM admin_second_step_passkeys ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found []Passkey
	for rows.Next() {
		var key Passkey
		var credential []byte
		if err := rows.Scan(&key.ID, &key.Name, &key.UserHandle, &credential, &key.CreatedAt, &key.LastUsedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(credential, &key.Credential); err != nil {
			return nil, err
		}
		found = append(found, key)
	}
	return found, rows.Err()
}

// AddPasskey guarda uma chave nova. Devolve se os codigos de recuperacao dados ficaram.
func (v Vault) AddPasskey(ctx context.Context, name string, handle []byte, credential *webauthn.Credential, digests []string) (bool, error) {
	data, err := json.Marshal(credential)
	if err != nil {
		return false, err
	}
	return v.enable(ctx, digests, `
		INSERT INTO admin_second_step_passkeys (name, user_handle, credential_id, credential) VALUES ($1, $2, $3, $4)`,
		name, handle, credential.ID, string(data))
}

// UsedPasskey guarda o contador que a chave devolveu. Falso se entretanto foi retirada.
func (v Vault) UsedPasskey(ctx context.Context, credential *webauthn.Credential) (bool, error) {
	data, err := json.Marshal(credential)
	if err != nil {
		return false, err
	}
	return changed(v.DB.ExecContext(ctx, `
		UPDATE admin_second_step_passkeys SET credential = $2, last_used_at = CURRENT_TIMESTAMP WHERE credential_id = $1`, credential.ID, string(data)))
}

// RemovePasskey e RemoveSecret tiram um meio; com o ultimo saem tambem os
// codigos de recuperacao, que ja nao servem para nada.
func (v Vault) RemovePasskey(ctx context.Context, id string) error {
	return v.remove(ctx, `DELETE FROM admin_second_step_passkeys WHERE id::text = $1`, id)
}

func (v Vault) RemoveSecret(ctx context.Context) error {
	return v.remove(ctx, `DELETE FROM admin_second_step_totp`)
}

func (v Vault) remove(ctx context.Context, query string, args ...any) error {
	return v.transaction(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			DELETE FROM admin_second_step_recovery
			WHERE NOT EXISTS (SELECT 1 FROM admin_second_step_totp) AND NOT EXISTS (SELECT 1 FROM admin_second_step_passkeys)`)
		return err
	})
}

// Clear desliga tudo.
func (v Vault) Clear(ctx context.Context) error {
	return v.transaction(ctx, func(tx *sql.Tx) error {
		for _, table := range []string{"admin_second_step_totp", "admin_second_step_passkeys", "admin_second_step_recovery"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table); err != nil {
				return err
			}
		}
		return nil
	})
}
