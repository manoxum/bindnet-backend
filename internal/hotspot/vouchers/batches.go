// vouchers/batches.go le os lotes de vouchers - um lote agrupa todos os
// vouchers criados numa mesma emissao (vouchers/issue.go) para permitir listar
// e imprimir a emissao inteira de uma vez no painel.
package vouchers

import (
	"database/sql"
	"time"

	"bindnet/backend/internal/hotspot/store/voucherstore"
)

type hotspotVoucherBatch struct {
	ID string `json:"id"`
	voucherstore.Terms
	AmountUnit    string    `json:"amountUnit"`
	Quantity      int       `json:"quantity"`
	Note          string    `json:"note,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	ActiveCount   int       `json:"activeCount"`
	RedeemedCount int       `json:"redeemedCount"`
	RevokedCount  int       `json:"revokedCount"`
	ExpiredCount  int       `json:"expiredCount"`
}

const batchQuery = `
	SELECT t.id, t.amount_unit, t.quantity, COALESCE(t.note, ''), t.created_at,
	       c.active, c.redeemed, c.revoked, c.expired, ` + voucherstore.TermsColumns + `
	FROM hotspot_voucher_batches t
	LEFT JOIN hotspot_profiles p ON p.id = t.profile_id
	CROSS JOIN LATERAL (
		SELECT COUNT(*) FILTER (WHERE s = 'active') AS active, COUNT(*) FILTER (WHERE s = 'redeemed') AS redeemed,
		       COUNT(*) FILTER (WHERE s = 'revoked') AS revoked, COUNT(*) FILTER (WHERE s = 'expired') AS expired
		FROM (SELECT ` + voucherstore.StatusSQL + ` AS s FROM hotspot_vouchers v WHERE v.batch_id = t.id) states
	) c`

func scanBatch(row interface{ Scan(...any) error }) (hotspotVoucherBatch, error) {
	var b hotspotVoucherBatch
	err := row.Scan(append([]any{&b.ID, &b.AmountUnit, &b.Quantity, &b.Note, &b.CreatedAt,
		&b.ActiveCount, &b.RedeemedCount, &b.RevokedCount, &b.ExpiredCount}, b.Terms.Dest()...)...)
	return b, err
}

func listVoucherBatches(db *sql.DB) ([]hotspotVoucherBatch, error) {
	rows, err := db.Query(batchQuery + ` ORDER BY t.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	batches := []hotspotVoucherBatch{}
	for rows.Next() {
		b, err := scanBatch(rows)
		if err != nil {
			return nil, err
		}
		batches = append(batches, b)
	}
	return batches, rows.Err()
}

func getVoucherBatch(db *sql.DB, id string) (hotspotVoucherBatch, error) {
	return scanBatch(db.QueryRow(batchQuery+` WHERE t.id = $1`, id))
}

func insertBatch(tx *sql.Tx, b *hotspotVoucherBatch) error {
	return tx.QueryRow(`
		INSERT INTO hotspot_voucher_batches (id, amount_bytes, amount_unit, quantity, note, profile_id, activation_expires_at,
		                                     subscription_duration_value, subscription_duration_unit)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, $9)
		RETURNING created_at
	`, b.ID, b.AmountBytes, b.AmountUnit, b.Quantity, b.Note, b.ProfileID, b.ActivationExpiresAt,
		b.SubscriptionDurationValue, b.SubscriptionDurationUnit).Scan(&b.CreatedAt)
}
