package subscriptionstore

import (
	"database/sql"
	"errors"
	"time"

	"bindnet/backend/internal/hotspot/store/profilestore"
)

// Expiry devolve quando acaba um prazo que comece agora (nil = sem prazo).
func (d Duration) Expiry(now time.Time) *time.Time {
	end, _ := d.from(now, 0)
	return end
}

func (d Duration) from(base time.Time, anchorDay int) (*time.Time, int) {
	if d.Value == nil {
		return nil, 0
	}
	end, anchor := d.add(base, anchorDay)
	return &end, anchor
}

// Start inscreve o dispositivo no perfil. A subscricao anterior, se houver,
// tem de ser terminada antes (Finish).
func Start(tx *sql.Tx, mac, profileID, code string, d Duration, now time.Time) (*time.Time, error) {
	end, anchor := d.from(now, 0)
	if _, err := tx.Exec(`
		INSERT INTO hotspot_device_subscriptions (mac_address, profile_id, voucher_code, started_at, expires_at, anchor_day)
		VALUES ($1, $2, $3, $4, $5, $6)
	`, mac, profileID, code, now, end, anchor); err != nil {
		return nil, err
	}
	return end, setProfile(tx, mac, profileID)
}

// Extend soma o prazo ao que falta. Sem prazo de um dos lados, fica sem prazo.
func Extend(tx *sql.Tx, s Subscription, code string, d Duration) (*time.Time, error) {
	if s.ExpiresAt == nil {
		return nil, nil
	}
	end, anchor := d.from(*s.ExpiresAt, s.anchorDay)
	_, err := tx.Exec(`
		UPDATE hotspot_device_subscriptions SET expires_at = $2, anchor_day = $3, voucher_code = $4 WHERE id = $1
	`, s.ID, end, anchor, code)
	return end, err
}

// Finish termina a subscricao sem mexer no perfil do dispositivo.
func Finish(tx *sql.Tx, s Subscription, status string, at time.Time) error {
	_, err := tx.Exec(`UPDATE hotspot_device_subscriptions SET status = $2, ended_at = $3 WHERE id = $1`, s.ID, status, at)
	return err
}

// Assign e a escolha do admin: muda o perfil e termina a subscricao que
// houver, que devolve para ficar na auditoria.
func Assign(db *sql.DB, mac, profileID string) (*Subscription, error) {
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, found, err := profilestore.GetProfileShared(tx, profileID); err != nil {
		return nil, err
	} else if !found {
		return nil, errors.New("perfil nao encontrado")
	}
	if _, err := LockDevice(tx, mac); err != nil {
		return nil, err
	}
	current, err := Active(tx, mac)
	if err != nil {
		return nil, err
	}
	if current != nil {
		now, err := Now(tx)
		if err != nil {
			return nil, err
		}
		if err := Finish(tx, *current, Cancelled, now); err != nil {
			return nil, err
		}
	}
	if err := setProfile(tx, mac, profileID); err != nil {
		return nil, err
	}
	return current, tx.Commit()
}

// setProfile so toca a coluna profile_id: nunca o nome nem o fabricante.
func setProfile(tx *sql.Tx, mac, profileID string) error {
	_, err := tx.Exec(`UPDATE hotspot_device_info SET profile_id = $2 WHERE mac_address = $1`, mac, profileID)
	return err
}
