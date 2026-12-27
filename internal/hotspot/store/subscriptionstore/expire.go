package subscriptionstore

import (
	"context"
	"database/sql"
	"errors"

	"bindnet/backend/internal/hotspot/store/profilestore"
)

// ExpireDue termina as subscricoes vencidas e devolve esses dispositivos ao
// perfil Padrao. Uma falha num dispositivo nao prende os outros.
func ExpireDue(ctx context.Context, db *sql.DB) ([]Subscription, error) {
	macs, err := dueMACs(ctx, db)
	if err != nil {
		return nil, err
	}
	var ended []Subscription
	var failures []error
	for _, mac := range macs {
		s, err := expireDevice(ctx, db, mac)
		if err != nil {
			failures = append(failures, err)
		} else if s != nil {
			ended = append(ended, *s)
		}
	}
	return ended, errors.Join(failures...)
}

func dueMACs(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT mac_address FROM hotspot_device_subscriptions
		WHERE status = 'active' AND expires_at <= clock_timestamp()
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var macs []string
	for rows.Next() {
		var mac string
		if err := rows.Scan(&mac); err != nil {
			return nil, err
		}
		macs = append(macs, mac)
	}
	return macs, rows.Err()
}

func expireDevice(ctx context.Context, db *sql.DB, mac string) (*Subscription, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	current, err := LockDevice(tx, mac)
	if err != nil {
		return nil, err
	}
	ended, _, err := ExpireLocked(tx, mac, current)
	if err != nil || ended == nil {
		return nil, err
	}
	return ended, tx.Commit()
}

// ExpireLocked faz o mesmo a um dispositivo ja trancado e devolve o perfil com
// que ele fica. Volta a ler a subscricao: pode ter sido renovada entretanto.
func ExpireLocked(tx *sql.Tx, mac, current string) (*Subscription, string, error) {
	s, err := Active(tx, mac)
	if err != nil || s == nil {
		return nil, current, err
	}
	now, err := Now(tx)
	if err != nil || !s.Due(now) {
		return nil, current, err
	}
	if err := Finish(tx, *s, Expired, *s.ExpiresAt); err != nil {
		return nil, current, err
	}
	if current != s.ProfileID {
		return s, current, nil
	}
	return s, profilestore.DefaultProfileID, setProfile(tx, mac, profilestore.DefaultProfileID)
}
