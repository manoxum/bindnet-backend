package relay

import (
	"context"
	"database/sql"
)

// Offer e uma escolha do dono deste no: repassar Service a um par. O dono do
// servico fica preso ao fingerprint, para outro no nao herdar a escolha so por
// oferecer o mesmo nome.
type Offer struct {
	PairingID        string
	Service          string
	OwnerFingerprint string
}

func listOffers(ctx context.Context, db *sql.DB) ([]Offer, error) {
	rows, err := db.QueryContext(ctx, `SELECT pairing_id::text, service, owner_fingerprint FROM mesh_relay_offers ORDER BY service, created_at, pairing_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var offers []Offer
	for rows.Next() {
		var o Offer
		if err := rows.Scan(&o.PairingID, &o.Service, &o.OwnerFingerprint); err != nil {
			return nil, err
		}
		offers = append(offers, o)
	}
	return offers, rows.Err()
}

// Clear deixa de repassar seja o que for a um par.
func Clear(ctx context.Context, db *sql.DB, pairingID string) error {
	return replaceOffers(ctx, db, pairingID, nil)
}

// replaceOffers troca tudo o que se repassa a um par.
func replaceOffers(ctx context.Context, db *sql.DB, pairingID string, offers []Offer) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM mesh_relay_offers WHERE pairing_id = $1::uuid`, pairingID); err != nil {
		return err
	}
	for _, o := range offers {
		if _, err := tx.ExecContext(ctx, `INSERT INTO mesh_relay_offers (pairing_id, service, owner_fingerprint) VALUES ($1::uuid, $2, $3)`, pairingID, o.Service, o.OwnerFingerprint); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func deleteOffer(ctx context.Context, db *sql.DB, pairingID, service string) (bool, error) {
	result, err := db.ExecContext(ctx, `DELETE FROM mesh_relay_offers WHERE pairing_id = $1::uuid AND service = $2`, pairingID, service)
	if err != nil {
		return false, err
	}
	removed, err := result.RowsAffected()
	return removed > 0, err
}

// sweep esquece as escolhas de emparelhamentos que terminaram, de um lado ou do
// outro: um emparelhamento novo com o mesmo no comeca sem repassar nada.
func sweep(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `DELETE FROM mesh_relay_offers o
WHERE NOT EXISTS (SELECT 1 FROM mesh_pairings p WHERE p.id = o.pairing_id AND p.state = 'active')
   OR NOT EXISTS (SELECT 1 FROM mesh_pairings p WHERE p.peer_fingerprint = o.owner_fingerprint AND p.state = 'active')`)
	return err
}
