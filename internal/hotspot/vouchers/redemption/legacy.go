package redemption

import (
	"database/sql"

	"bindnet/backend/internal/hotspot/credit/ledger"
	"bindnet/backend/internal/hotspot/store/limitstore"
)

// redeemLegacy resgata um voucher emitido antes de haver perfil alvo: soma o
// credito e passa o dispositivo ao tipo "credito" com configuracao propria,
// tal como sempre fez.
func redeemLegacy(tx *sql.Tx, t ticket, mac string) (Result, error) {
	if err := claim(tx, t.Code, mac); err != nil {
		return Result{}, err
	}
	if _, err := tx.Exec(`
		INSERT INTO hotspot_device_credit (mac_address, enabled, configured)
		VALUES ($1, true, true)
		ON CONFLICT (mac_address) DO UPDATE SET enabled = true, configured = true
	`, mac); err != nil {
		return Result{}, err
	}

	// Resgatar um voucher e a unica acao de auto-servico do usuario final
	// (sem acesso ao painel para escolher o tipo de limitacao pela aba de
	// limites) - por isso forca o dispositivo para o tipo "credito" aqui,
	// preservando taxa/cota se ja houver override (ver limitstore.setDeviceLimitType).
	if _, err := tx.Exec(`
		INSERT INTO hotspot_device_limits (mac_address, limit_type)
		VALUES ($1, $2)
		ON CONFLICT (mac_address) DO UPDATE SET limit_type = EXCLUDED.limit_type, updated_at = CURRENT_TIMESTAMP
	`, mac, limitstore.LimitTypeCredit); err != nil {
		return Result{}, err
	}

	var account ledger.Account
	err := tx.QueryRow(`
		UPDATE hotspot_device_credit
		SET balance_bytes = CASE
		        WHEN plafond_bytes IS NOT NULL THEN LEAST(balance_bytes + $2, plafond_bytes)
		        ELSE balance_bytes + $2
		    END,
		    updated_at = CURRENT_TIMESTAMP
		WHERE mac_address = $1
		RETURNING mac_address, enabled, balance_bytes, recharge_amount_bytes, recharge_period,
		          plafond_bytes, next_recharge_at, blocked_by_credit, configured
	`, mac, t.AmountBytes).Scan(&account.MACAddress, &account.Enabled, &account.BalanceBytes, &account.RechargeAmountBytes,
		&account.RechargePeriod, &account.PlafondBytes, &account.NextRechargeAt, &account.BlockedByCredit, &account.Configured)
	if err != nil {
		return Result{}, err
	}

	if _, err := tx.Exec(`
		INSERT INTO hotspot_device_credit_history (mac_address, entry_type, amount_bytes, balance_after_bytes)
		VALUES ($1, 'voucher_redemption', $2, $3)
	`, mac, t.AmountBytes, account.BalanceBytes); err != nil {
		return Result{}, err
	}

	return Result{Account: account, LimitType: limitstore.LimitTypeCredit}, nil
}
