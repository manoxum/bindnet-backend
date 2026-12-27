package redemption

import (
	"database/sql"
	"fmt"
	"time"

	"bindnet/backend/internal/hotspot/credit/ledger"
	"bindnet/backend/internal/hotspot/store/profilestore"
	"bindnet/backend/internal/hotspot/store/subscriptionstore"
	"bindnet/backend/internal/hotspot/vouchers"
)

// clockSlack tolera pequenos acertos do relogio entre a emissao e o resgate.
const clockSlack = 5 * time.Minute

func redeemProfile(tx *sql.Tx, t ticket, mac string, confirmSwitch bool) (Result, error) {
	// Ordem dos trincos: perfil, dispositivo, voucher (ver subscriptionstore).
	target, found, err := profilestore.GetProfileShared(tx, t.ProfileID.String)
	if err != nil {
		return Result{}, err
	}
	if !found {
		return Result{}, vouchers.ErrInvalid
	}
	current, err := subscriptionstore.LockDevice(tx, mac)
	if err != nil {
		return Result{}, err
	}
	if err := claim(tx, t.Code, mac); err != nil {
		return Result{}, err
	}
	now, err := subscriptionstore.Now(tx)
	if err != nil {
		return Result{}, err
	}
	// Um computador que arrancou com a data atrasada daria um prazo ja vencido
	// assim que o relogio se acertasse.
	if now.Before(t.CreatedAt.Add(-clockSlack)) {
		return Result{}, fmt.Errorf("%w: a data deste Bindnet está errada, tente daqui a pouco", vouchers.ErrNotSpent)
	}

	result := Result{}
	ended, current, err := subscriptionstore.ExpireLocked(tx, mac, current)
	if err != nil {
		return Result{}, err
	}
	if ended != nil {
		result.add("subscription_expired", *ended, ended.ExpiresAt)
	}
	sub, err := subscriptionstore.Active(tx, mac)
	if err != nil {
		return Result{}, err
	}
	if current == target.ID {
		err = result.renew(tx, t, target, sub, mac)
	} else {
		err = result.join(tx, t, target, current, sub, mac, now, confirmSwitch)
	}
	if err != nil {
		return Result{}, err
	}
	result.LimitType = target.LimitType
	result.Account, err = creditVoucher(tx, mac, target, t.AmountBytes)
	return result, err
}

// renew: o dispositivo ja esta no perfil. Soma o prazo; quem o tem sem prazo
// (dado pelo admin ou por outro voucher) nunca passa a ter um.
func (r *Result) renew(tx *sql.Tx, t ticket, target profilestore.Profile, sub *subscriptionstore.Subscription, mac string) error {
	if sub == nil || sub.ExpiresAt == nil {
		if t.AmountBytes <= 0 {
			return fmt.Errorf("%w: este dispositivo já tem o perfil %s sem prazo", vouchers.ErrNotSpent, target.Name)
		}
		return nil
	}
	end, err := subscriptionstore.Extend(tx, *sub, t.Code, t.Duration)
	if err != nil {
		return err
	}
	r.add("subscription_renewed", subscriptionstore.Subscription{MAC: mac, ProfileID: target.ID, VoucherCode: t.Code}, end)
	return nil
}

// join inscreve o dispositivo noutro perfil. Sair do Padrao nao tira nada a
// ninguem; sair de qualquer outro pede confirmacao.
func (r *Result) join(tx *sql.Tx, t ticket, target profilestore.Profile, current string, sub *subscriptionstore.Subscription, mac string, now time.Time, confirmed bool) error {
	if current != profilestore.DefaultProfileID && !confirmed {
		from, _, err := profilestore.GetProfile(tx, current)
		if err != nil {
			return err
		}
		account, err := ledger.EnsureAccount(tx, mac)
		if err != nil {
			return err
		}
		return newConflict(from, target, sub, account, t.Duration.Expiry(now))
	}
	if sub != nil {
		if err := subscriptionstore.Finish(tx, *sub, subscriptionstore.Replaced, now); err != nil {
			return err
		}
		r.add("subscription_replaced", *sub, sub.ExpiresAt)
	}
	end, err := subscriptionstore.Start(tx, mac, target.ID, t.Code, t.Duration, now)
	if err != nil {
		return err
	}
	r.add("subscription_started", subscriptionstore.Subscription{MAC: mac, ProfileID: target.ID, VoucherCode: t.Code}, end)
	return nil
}

func (r *Result) add(event string, s subscriptionstore.Subscription, end *time.Time) {
	r.Events = append(r.Events, Event{Type: event, Details: subscriptionstore.AuditDetails(s, end)})
}
