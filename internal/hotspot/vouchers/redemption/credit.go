package redemption

import (
	"database/sql"

	"bindnet/backend/internal/hotspot/credit/ledger"
	"bindnet/backend/internal/hotspot/store/limitstore"
	"bindnet/backend/internal/hotspot/store/profilestore"
)

// creditVoucher poe a conta com a politica do perfil e soma o valor do voucher.
// A politica vai primeiro: com o teto do perfil anterior, parte do valor
// comprado perdia-se.
func creditVoucher(tx *sql.Tx, mac string, target profilestore.Profile, amountBytes int64) (ledger.Account, error) {
	account, err := ledger.EnsureAccount(tx, mac)
	if err != nil {
		return account, err
	}
	if target.LimitType == limitstore.LimitTypeCredit {
		if account, err = followProfile(tx, account, target); err != nil {
			return account, err
		}
	}
	if amountBytes <= 0 {
		return account, nil
	}
	// Soma ao saldo que houver. O teto limita a soma, mas nunca corta um saldo
	// que ja o passava. Vale mesmo que o admin tenha mudado o tipo do perfil
	// depois da emissao: o valor comprado fica guardado.
	if err := tx.QueryRow(`
		UPDATE hotspot_device_credit
		SET balance_bytes = GREATEST(balance_bytes, LEAST(balance_bytes + $2, COALESCE(plafond_bytes, balance_bytes + $2))),
		    updated_at = CURRENT_TIMESTAMP
		WHERE mac_address = $1
		RETURNING balance_bytes
	`, mac, amountBytes).Scan(&account.BalanceBytes); err != nil {
		return account, err
	}
	return account, ledger.RecordHistory(tx, mac, "voucher_redemption", amountBytes, account.BalanceBytes)
}

// followProfile volta a ligar a conta ao perfil quando so um voucher antigo a
// tinha separado (sem recarga nem teto proprios nao ha nada do admin a
// perder). Uma politica escrita pelo admin para este dispositivo mantem-se.
func followProfile(tx *sql.Tx, account ledger.Account, target profilestore.Profile) (ledger.Account, error) {
	if account.Configured {
		if !ledger.PolicyMatches(account, ledger.Policy{}) {
			return account, nil
		}
		if _, err := tx.Exec(`UPDATE hotspot_device_credit SET configured = false WHERE mac_address = $1`, account.MACAddress); err != nil {
			return account, err
		}
		account.Configured = false
	}
	policy := ledger.Policy{
		RechargeAmountBytes: target.CreditRechargeAmountBytes,
		RechargePeriod:      target.CreditRechargePeriod,
		PlafondBytes:        target.CreditPlafondBytes,
	}
	if ledger.PolicyMatches(account, policy) {
		return account, nil
	}
	return ledger.ApplyPolicy(tx, account.MACAddress, policy)
}
