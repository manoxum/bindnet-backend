// Package vault guarda o segundo passo na base: o segredo do codigo temporario
// (cifrado), as passkeys e os resumos dos codigos de recuperacao. Estas tabelas
// ficam fora das copias de seguranca: restaurar noutro computador nao pode
// deixar ninguem de fora.
package vault

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

const undefinedTable = "42P01"

type Vault struct {
	DB  *sql.DB
	Key Keyfile
}

// State e o que esta ligado; nunca leva segredos.
type State struct {
	CodeSince *time.Time
	Passkeys  []Passkey
	Recovery  int
}

// Enabled: basta um dos dois para a entrada pedir o segundo passo.
func (s State) Enabled() bool { return s.CodeSince != nil || len(s.Passkeys) > 0 }

func (v Vault) State(ctx context.Context) (State, error) {
	var state State
	err := v.DB.QueryRowContext(ctx, `
		SELECT (SELECT created_at FROM admin_second_step_totp WHERE id = 1),
		       (SELECT COUNT(*) FROM admin_second_step_recovery WHERE used_at IS NULL)`).Scan(&state.CodeSince, &state.Recovery)
	// Sem as tabelas (migracao por correr) nunca ninguem o ligou: a entrada fica
	// como era. Qualquer outra falha da base fecha.
	var failure *pgconn.PgError
	if errors.As(err, &failure) && failure.Code == undefinedTable {
		return State{}, nil
	}
	if err != nil {
		return State{}, err
	}
	state.Passkeys, err = v.passkeys(ctx)
	return state, err
}

// Secret abre o segredo do codigo temporario.
func (v Vault) Secret(ctx context.Context) ([]byte, error) {
	var sealed string
	if err := v.DB.QueryRowContext(ctx, `SELECT secret FROM admin_second_step_totp WHERE id = 1`).Scan(&sealed); err != nil {
		return nil, err
	}
	return v.Key.unseal(sealed)
}

// SpendStep marca o passo de tempo como usado. A condicao na propria escrita
// deixa passar so um de dois pedidos simultaneos com o mesmo codigo.
func (v Vault) SpendStep(ctx context.Context, step int64) (bool, error) {
	return changed(v.DB.ExecContext(ctx, `UPDATE admin_second_step_totp SET last_step = $1 WHERE id = 1 AND last_step < $1`, step))
}

// SpendRecovery gasta um codigo de recuperacao.
func (v Vault) SpendRecovery(ctx context.Context, digest string) (bool, error) {
	return changed(v.DB.ExecContext(ctx, `UPDATE admin_second_step_recovery SET used_at = CURRENT_TIMESTAMP WHERE digest = $1 AND used_at IS NULL`, digest))
}

// SaveSecret liga o codigo temporario; step e o do codigo que o confirmou, que
// ja nao serve para entrar. Devolve se os codigos de recuperacao dados ficaram.
func (v Vault) SaveSecret(ctx context.Context, secret []byte, step int64, digests []string) (bool, error) {
	sealed, err := v.Key.seal(secret)
	if err != nil {
		return false, err
	}
	return v.enable(ctx, digests, `
		INSERT INTO admin_second_step_totp (id, secret, last_step) VALUES (1, $1, $2)
		ON CONFLICT (id) DO UPDATE SET secret = EXCLUDED.secret, last_step = EXCLUDED.last_step, created_at = CURRENT_TIMESTAMP`, sealed, step)
}

// enable liga um meio e, se for o primeiro, guarda tambem os codigos de
// recuperacao: nunca ha segundo passo sem saida.
func (v Vault) enable(ctx context.Context, digests []string, query string, args ...any) (seeded bool, err error) {
	err = v.transaction(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}
		var held int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM admin_second_step_recovery`).Scan(&held); err != nil || held > 0 {
			return err
		}
		seeded = true
		return seed(ctx, tx, digests)
	})
	return seeded && err == nil, err
}

// ReplaceRecovery troca todos os codigos: os anteriores deixam de servir.
func (v Vault) ReplaceRecovery(ctx context.Context, digests []string) error {
	return v.transaction(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM admin_second_step_recovery`); err != nil {
			return err
		}
		return seed(ctx, tx, digests)
	})
}

func seed(ctx context.Context, tx *sql.Tx, digests []string) error {
	for _, digest := range digests {
		if _, err := tx.ExecContext(ctx, `INSERT INTO admin_second_step_recovery (digest) VALUES ($1)`, digest); err != nil {
			return err
		}
	}
	return nil
}

// transaction corre uma alteracao de cada vez: duas a par podiam deixar codigos
// de recuperacao sem segundo passo, ou o contrario.
func (v Vault) transaction(ctx context.Context, change func(*sql.Tx) error) error {
	tx, err := v.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `LOCK TABLE admin_second_step_recovery IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return err
	}
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func changed(result sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// Missing diz se o erro e so nao haver codigo temporario ligado.
func Missing(err error) bool { return errors.Is(err, sql.ErrNoRows) }
