package voucherstore

import (
	"time"
)

// Terms e o que um voucher da: comum ao lote e a cada codigo. ProfileID vazio
// = voucher antigo, so de credito.
type Terms struct {
	ProfileID                 string     `json:"profileId,omitempty"`
	ProfileName               string     `json:"profileName,omitempty"` // vazio se o perfil ja nao existe
	AmountBytes               int64      `json:"amountBytes"`           // 0 = sem credito
	ActivationExpiresAt       *time.Time `json:"activationExpiresAt,omitempty"`
	SubscriptionDurationValue *int       `json:"subscriptionDurationValue,omitempty"` // ausente = sem prazo
	SubscriptionDurationUnit  string     `json:"subscriptionDurationUnit,omitempty"`
}

// TermsColumns le Terms de um voucher ou de um lote, com o perfil junto em p.
const TermsColumns = `COALESCE(profile_id::text, ''), COALESCE(p.name, ''), amount_bytes, activation_expires_at,
	subscription_duration_value, subscription_duration_unit`

// Dest sao os destinos de Scan, na ordem de TermsColumns.
func (t *Terms) Dest() []any {
	return []any{&t.ProfileID, &t.ProfileName, &t.AmountBytes, &t.ActivationExpiresAt, &t.SubscriptionDurationValue, &t.SubscriptionDurationUnit}
}

// StatusSQL e o estado a mostrar do voucher v: um codigo por usar que passou da
// validade conta como "expired", sem ser preciso um servico a marca-lo.
const StatusSQL = `CASE WHEN v.status = 'active' AND v.activation_expires_at <= CURRENT_TIMESTAMP THEN 'expired' ELSE v.status END`

type Voucher struct {
	Terms
	Code          string     `json:"code"`
	BatchID       string     `json:"batchId,omitempty"`
	Status        string     `json:"status"`
	Note          string     `json:"note,omitempty"`
	RedeemedByMAC string     `json:"redeemedByMac,omitempty"`
	RedeemedAt    *time.Time `json:"redeemedAt,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
}
