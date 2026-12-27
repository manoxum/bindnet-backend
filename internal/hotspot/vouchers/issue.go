package vouchers

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"bindnet/backend/internal/hotspot/store/limitstore"
	"bindnet/backend/internal/hotspot/store/profilestore"
	"bindnet/backend/internal/hotspot/store/subscriptionstore"
	"bindnet/backend/internal/hotspot/store/voucherstore"
)

const (
	maxVoucherBatchSize  = 100
	maxActivationDays    = 3650
	defaultAmountUnit    = "gbyte"
	defaultDurationUnit  = "day"
	hoursPerActivatedDay = 24 * time.Hour
)

var profileIDPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

// voucherAmountUnits e o mesmo conjunto de limitstore.RateUnit usado no frontend
// (hotspot-limits-types.ts) - validado aqui so para nao gravar lixo na
// coluna com CHECK do Postgres (ver migration
// 20260707050000_hotspot_voucher_batch_amount_unit).
var voucherAmountUnits = map[string]bool{
	"kbit": true, "mbit": true, "gbit": true,
	"kbyte": true, "mbyte": true, "gbyte": true,
}

type hotspotVoucherIssueRequest struct {
	ProfileID                 string `json:"profileId"`
	AmountBytes               int64  `json:"amountBytes"` // so com perfil do tipo credito
	AmountUnit                string `json:"amountUnit"`
	Quantity                  int    `json:"quantity"`
	ActivationValidityDays    *int   `json:"activationValidityDays"`    // ausente = sem validade
	SubscriptionDurationValue *int   `json:"subscriptionDurationValue"` // ausente = sem prazo
	SubscriptionDurationUnit  string `json:"subscriptionDurationUnit"`
	Note                      string `json:"note,omitempty"`
}

// errIssue marca um pedido de emissao que nao se pode cumprir.
var errIssue = errors.New("emissão recusada")

func refuse(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errIssue, fmt.Sprintf(format, args...))
}

// normalize preenche o que falta e recusa o que nao depende do perfil.
func (r *hotspotVoucherIssueRequest) normalize() error {
	if r.Quantity <= 0 {
		r.Quantity = 1
	}
	if r.AmountUnit == "" {
		r.AmountUnit = defaultAmountUnit
	}
	if r.SubscriptionDurationUnit == "" {
		r.SubscriptionDurationUnit = defaultDurationUnit
	}
	r.Note = strings.TrimSpace(r.Note)
	duration := subscriptionstore.Duration{Value: r.SubscriptionDurationValue, Unit: r.SubscriptionDurationUnit}
	switch {
	case !profileIDPattern.MatchString(r.ProfileID):
		return refuse("escolha o perfil que o voucher dá")
	case r.Quantity > maxVoucherBatchSize:
		return refuse("no máximo %d vouchers por emissão", maxVoucherBatchSize)
	case r.AmountBytes < 0 || !voucherAmountUnits[r.AmountUnit]:
		return refuse("valor inválido")
	case r.ActivationValidityDays != nil && (*r.ActivationValidityDays <= 0 || *r.ActivationValidityDays > maxActivationDays):
		return refuse("a validade para ativação tem de ser entre 1 e %d dias", maxActivationDays)
	case !duration.Valid():
		return refuse("duração da subscrição inválida")
	}
	return nil
}

// checkProfile recusa vouchers que prometiam o que o perfil nao da.
func (r *hotspotVoucherIssueRequest) checkProfile(profile profilestore.Profile) error {
	switch {
	case profile.LimitType == limitstore.LimitTypeCustom:
		return refuse("o perfil %s é personalizado por dispositivo e não pode ser vendido em voucher", profile.Name)
	case r.AmountBytes > 0 && profile.LimitType != limitstore.LimitTypeCredit:
		return refuse("o perfil %s não é de crédito: o voucher não pode ter valor", profile.Name)
	case profile.CreditPlafondBytes != nil && r.AmountBytes > *profile.CreditPlafondBytes:
		return refuse("o valor passa do teto de crédito do perfil %s", profile.Name)
	}
	return nil
}

// issueVoucherBatch cria o lote e os seus vouchers, ou nada. O perfil fica
// trancado: nao pode ser apagado a meio da emissao.
func issueVoucherBatch(db *sql.DB, req hotspotVoucherIssueRequest) (hotspotVoucherBatch, []voucherstore.Voucher, error) {
	fail := func(err error) (hotspotVoucherBatch, []voucherstore.Voucher, error) {
		return hotspotVoucherBatch{}, nil, err
	}
	if err := req.normalize(); err != nil {
		return fail(err)
	}
	batchID, err := voucherstore.GenerateBatchID()
	if err != nil {
		return fail(err)
	}
	tx, err := db.Begin()
	if err != nil {
		return fail(err)
	}
	defer tx.Rollback()
	profile, found, err := profilestore.GetProfileShared(tx, req.ProfileID)
	if err != nil {
		return fail(err)
	}
	if !found {
		return fail(refuse("perfil não encontrado"))
	}
	if err := req.checkProfile(profile); err != nil {
		return fail(err)
	}
	now, err := subscriptionstore.Now(tx)
	if err != nil {
		return fail(err)
	}
	batch := hotspotVoucherBatch{ID: batchID, AmountUnit: req.AmountUnit, Quantity: req.Quantity, Note: req.Note, ActiveCount: req.Quantity,
		Terms: voucherstore.Terms{ProfileID: profile.ID, ProfileName: profile.Name, AmountBytes: req.AmountBytes,
			SubscriptionDurationValue: req.SubscriptionDurationValue, SubscriptionDurationUnit: req.SubscriptionDurationUnit}}
	if req.ActivationValidityDays != nil {
		end := now.Add(time.Duration(*req.ActivationValidityDays) * hoursPerActivatedDay)
		batch.ActivationExpiresAt = &end
	}
	if err := insertBatch(tx, &batch); err != nil {
		return fail(err)
	}
	issued := make([]voucherstore.Voucher, 0, req.Quantity)
	for range req.Quantity {
		voucher, err := voucherstore.Insert(tx, batchID, batch.Terms, req.Note)
		if err != nil {
			return fail(err)
		}
		issued = append(issued, voucher)
	}
	return batch, issued, tx.Commit()
}
