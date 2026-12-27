// Package subscriptionstore guarda as subscricoes: por quanto tempo um
// dispositivo fica no perfil que um voucher lhe deu.
//
// A subscricao comanda hotspot_device_info.profile_id e nunca o substitui: os
// limites continuam a ler so esse ponteiro. Quem muda uma subscricao tranca
// primeiro o dispositivo (LockDevice); e isso que poe em fila um resgate, a
// expiracao e a troca feita pelo admin. Ordem dos trincos: perfil,
// dispositivo, voucher.
//
// Os prazos sao instantes absolutos lidos do relogio da base: parar o servico
// ou o computador nao os estende nem encurta.
package subscriptionstore

import (
	"database/sql"
	"errors"
	"time"

	"bindnet/backend/internal/hotspot/store/dbtx"
	"bindnet/backend/internal/hotspot/store/profilestore"
)

// Estados em que uma subscricao termina.
const (
	Expired   = "expired"
	Replaced  = "replaced"
	Cancelled = "cancelled"
)

type Subscription struct {
	ID          int64      `json:"-"`
	MAC         string     `json:"mac"`
	ProfileID   string     `json:"profileId"`
	ProfileName string     `json:"profileName"`
	VoucherCode string     `json:"voucherCode,omitempty"`
	StartedAt   time.Time  `json:"startedAt"`
	ExpiresAt   *time.Time `json:"expiresAt"` // nil = sem prazo
	anchorDay   int
}

// Due diz se o prazo ja passou.
func (s Subscription) Due(now time.Time) bool {
	return s.ExpiresAt != nil && !s.ExpiresAt.After(now)
}

// Now e o relogio da base. Dentro de uma transacao CURRENT_TIMESTAMP fica
// parado no inicio dela, antes de esperar pelos trincos.
func Now(q dbtx.Querier) (now time.Time, err error) {
	err = q.QueryRow(`SELECT clock_timestamp()`).Scan(&now)
	return now.UTC(), err
}

// LockDevice tranca o dispositivo ate ao fim da transacao e devolve o perfil dele.
func LockDevice(tx *sql.Tx, mac string) (profileID string, err error) {
	err = tx.QueryRow(`
		INSERT INTO hotspot_device_info (mac_address) VALUES ($1)
		ON CONFLICT (mac_address) DO UPDATE SET mac_address = EXCLUDED.mac_address
		RETURNING COALESCE(profile_id, $2)
	`, mac, profilestore.DefaultProfileID).Scan(&profileID)
	return profileID, err
}

// Active devolve a subscricao por terminar; pode ja ter passado do prazo.
func Active(q dbtx.Querier, mac string) (*Subscription, error) {
	var s Subscription
	err := q.QueryRow(`
		SELECT s.id, s.mac_address, s.profile_id, COALESCE(p.name, ''), COALESCE(s.voucher_code, ''), s.started_at, s.expires_at, s.anchor_day
		FROM hotspot_device_subscriptions s LEFT JOIN hotspot_profiles p ON p.id = s.profile_id
		WHERE s.mac_address = $1 AND s.status = 'active'
	`, mac).Scan(&s.ID, &s.MAC, &s.ProfileID, &s.ProfileName, &s.VoucherCode, &s.StartedAt, &s.ExpiresAt, &s.anchorDay)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s.StartedAt = s.StartedAt.UTC()
	if s.ExpiresAt != nil {
		*s.ExpiresAt = s.ExpiresAt.UTC()
	}
	return &s, nil
}

// AuditDetails descreve uma mudanca na trilha de auditoria.
func AuditDetails(s Subscription, end *time.Time) map[string]any {
	details := map[string]any{"mac": s.MAC, "profileId": s.ProfileID, "voucherCode": s.VoucherCode}
	if end != nil {
		details["expiresAt"] = end.Format(time.RFC3339)
	}
	return details
}
