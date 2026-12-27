// Package redemption resgata vouchers: gasta o codigo uma so vez e, na mesma
// transacao, inscreve o dispositivo no perfil do voucher e soma o credito.
// Se algo falhar, ou faltar a confirmacao de uma troca de perfil, a transacao
// desfaz-se e o codigo continua por usar.
package redemption

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"bindnet/backend/internal/hotspot/credit"
	"bindnet/backend/internal/hotspot/credit/ledger"
	"bindnet/backend/internal/hotspot/profiles"
	"bindnet/backend/internal/hotspot/store/limitstore"
	"bindnet/backend/internal/hotspot/store/subscriptionstore"
	"bindnet/backend/internal/hotspot/vouchers"
	"bindnet/backend/internal/workerapi"
)

// Event e uma mudanca de subscricao, para a auditoria.
type Event struct {
	Type    string
	Details map[string]any
}

type Result struct {
	Account   ledger.Account
	LimitType limitstore.LimitType
	Events    []Event
}

// ticket e o que o resgate precisa de saber do voucher.
type ticket struct {
	Code        string
	AmountBytes int64
	ProfileID   sql.NullString
	CreatedAt   time.Time
	Duration    subscriptionstore.Duration
}

// Redeem gasta o codigo em nome do dispositivo. confirmSwitch diz que a pessoa
// ja viu e aceitou perder o perfil atual; sem ele devolve *Conflict.
func Redeem(ctx context.Context, db *sql.DB, worker *workerapi.Client, code, mac string, confirmSwitch bool) (Result, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Result{}, err
	}
	defer tx.Rollback()

	// Leitura sem trinco: nada disto muda depois da emissao. Quem gasta e claim.
	t := ticket{Code: code}
	err = tx.QueryRow(`
		SELECT amount_bytes, profile_id, created_at, subscription_duration_value, subscription_duration_unit
		FROM hotspot_vouchers WHERE code = $1
	`, code).Scan(&t.AmountBytes, &t.ProfileID, &t.CreatedAt, &t.Duration.Value, &t.Duration.Unit)
	if errors.Is(err, sql.ErrNoRows) {
		return Result{}, vouchers.ErrInvalid
	}
	if err != nil {
		return Result{}, err
	}

	var result Result
	if t.ProfileID.Valid {
		result, err = redeemProfile(tx, t, mac, confirmSwitch)
	} else {
		result, err = redeemLegacy(tx, t, mac)
	}
	if err != nil {
		return Result{}, err
	}
	if err := tx.Commit(); err != nil {
		return Result{}, err
	}

	// Gravado: o que se segue so antecipa o proximo ciclo da reconciliacao.
	if t.ProfileID.Valid {
		profiles.ApplyDeviceLive(ctx, db, worker, mac)
	}
	if result.Account.BalanceBytes > 0 {
		_ = credit.UnblockIfNeeded(ctx, db, worker, mac, &result.Account)
	}
	return result, nil
}

// claim gasta o codigo: o UPDATE condicional e o trinco da linha garantem que
// so um de dois resgates simultaneos o consegue.
func claim(tx *sql.Tx, code, mac string) error {
	done, err := tx.Exec(`
		UPDATE hotspot_vouchers
		SET status = 'redeemed', redeemed_by_mac = $1, redeemed_at = clock_timestamp()
		WHERE code = $2 AND status = 'active'
		  AND (activation_expires_at IS NULL OR activation_expires_at > clock_timestamp())
	`, mac, code)
	if err != nil {
		return err
	}
	if rows, err := done.RowsAffected(); err != nil || rows == 0 {
		return errors.Join(err, vouchers.ErrInvalid)
	}
	return nil
}
