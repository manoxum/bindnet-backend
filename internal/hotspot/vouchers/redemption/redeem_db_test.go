package redemption_test

import (
	"context"
	"errors"
	"testing"

	"bindnet/backend/internal/hotspot/credit"
	"bindnet/backend/internal/hotspot/store/limitstore"
	"bindnet/backend/internal/hotspot/store/profilestore"
	"bindnet/backend/internal/hotspot/store/subscriptionstore"
	"bindnet/backend/internal/hotspot/vouchers"
	"bindnet/backend/internal/hotspot/vouchers/redemption"
)

const phone = "aa:00:00:00:00:01"

func TestOldVoucherStillOnlyAddsCredit(t *testing.T) {
	b := newBench(t)
	result := b.mustRedeem(b.voucher("", gigabyte, 0), phone, false)
	if result.Account.BalanceBytes != gigabyte || !result.Account.Configured || result.LimitType != limitstore.LimitTypeCredit || len(result.Events) != 0 {
		t.Fatalf("%+v", result)
	}
	b.expect(phone, profilestore.DefaultProfileID, -1)
}

func TestSubscribeRenewAndSwitch(t *testing.T) {
	b := newBench(t)
	basic, premium := b.profile("Residencial", "unlimited", nil), b.profile("Premium", "unlimited", nil)
	b.mustRedeem(b.voucher(basic, 0, 7), phone, false) // do Padrao, sem perguntas
	b.expect(phone, basic, 7)
	b.mustRedeem(b.voucher(basic, 0, 30), phone, false) // o mesmo perfil soma
	b.expect(phone, basic, 37)

	other := b.voucher(premium, 0, 7)
	_, err := b.redeem(other, phone, false)
	var conflict *redemption.Conflict
	if !errors.As(err, &conflict) || conflict.CurrentProfileName != "Residencial" || conflict.TargetProfileName != "Premium" ||
		conflict.CurrentExpiresAt == nil || conflict.TargetExpiresAt == nil || len(conflict.Warnings) != 1 {
		t.Fatalf("conflito = %+v, %v", conflict, err)
	}
	b.expect(phone, basic, 37)
	if b.status(other) != "active" {
		t.Fatal("o código foi gasto sem a troca")
	}
	result := b.mustRedeem(other, phone, true)
	b.expect(phone, premium, 7)
	if len(result.Events) != 2 || result.Events[0].Type != "subscription_replaced" || result.Events[1].Type != "subscription_started" {
		t.Fatalf("auditoria: %+v", result.Events)
	}
}

// Quem ja tem o perfil sem prazo nunca passa a ter um, nem gasta o codigo a toa.
func TestPermanentProfileIsNeverShortened(t *testing.T) {
	b := newBench(t)
	basic := b.profile("Residencial", "unlimited", nil)
	b.mustRedeem(b.voucher(basic, 0, 7), phone, false)
	b.mustRedeem(b.voucher(basic, 0, 0), phone, false)
	b.expect(phone, basic, 0)
	timed := b.voucher(basic, 0, 7)
	if _, err := b.redeem(timed, phone, false); !errors.Is(err, vouchers.ErrNotSpent) || b.status(timed) != "active" {
		t.Fatalf("%v, voucher %s", err, b.status(timed))
	}
	b.expect(phone, basic, 0)

	// O mesmo com um perfil dado pelo admin, que termina a subscricao.
	if cancelled, err := subscriptionstore.Assign(b.db, phone, basic); err != nil || cancelled == nil {
		t.Fatal(cancelled, err)
	}
	if _, err := b.redeem(timed, phone, false); !errors.Is(err, vouchers.ErrNotSpent) {
		t.Fatal(err)
	}
	b.expect(phone, basic, -1)
}

func TestVoucherThatCannotBeUsed(t *testing.T) {
	b := newBench(t)
	basic := b.profile("Residencial", "unlimited", nil)
	late, early, revoked := b.voucher(basic, 0, 7), b.voucher(basic, 0, 7), b.voucher(basic, 0, 7)
	b.exec(`UPDATE hotspot_vouchers SET activation_expires_at = now() - interval '1 second' WHERE code = $1`, late)
	b.exec(`UPDATE hotspot_vouchers SET status = 'revoked' WHERE code = $1`, revoked)
	for _, code := range []string{late, revoked, "NAO-EXISTE"} {
		if _, err := b.redeem(code, phone, true); !errors.Is(err, vouchers.ErrInvalid) {
			t.Fatalf("%s: %v", code, err)
		}
	}
	// Relogio atrasado: hoje e antes do dia em que o voucher foi emitido.
	b.exec(`UPDATE hotspot_vouchers SET created_at = now() + interval '1 day' WHERE code = $1`, early)
	if _, err := b.redeem(early, phone, true); !errors.Is(err, vouchers.ErrNotSpent) || b.status(early) != "active" {
		t.Fatal(err)
	}
	b.expect(phone, profilestore.DefaultProfileID, -1)
}

func TestCreditAddsUpUnderTheNewProfile(t *testing.T) {
	b := newBench(t)
	small, big := 2*gigabyte, 10*gigabyte
	a, c := b.profile("Crédito A", "credit", &small), b.profile("Crédito C", "credit", &big)
	b.mustRedeem(b.voucher("", gigabyte, 0), phone, false) // voucher antigo separa a conta do perfil
	b.mustRedeem(b.voucher(a, gigabyte, 30), phone, false)
	result := b.mustRedeem(b.voucher(c, 5*gigabyte, 30), phone, true)
	// 2 GB de antes + 5 GB; o teto de 2 GB do perfil anterior nao os corta.
	if result.Account.BalanceBytes != 7*gigabyte || result.Account.Configured || *result.Account.PlafondBytes != big {
		t.Fatalf("%+v", result.Account)
	}
}

// Bloqueado por falta de credito, compra um perfil sem limite: volta a navegar.
func TestVoucherUnblocksDeviceWithOwnCredit(t *testing.T) {
	b := newBench(t)
	free := b.profile("Livre", "unlimited", nil)
	b.exec(`INSERT INTO hotspot_device_credit (mac_address, configured, blocked_by_credit) VALUES ($1, true, true)`, phone)
	b.mustRedeem(b.voucher(free, 0, 7), phone, false)
	account, err := credit.SyncFromProfile(context.Background(), b.db, b.worker, phone)
	if err != nil || account.BlockedByCredit {
		t.Fatalf("%+v, %v", account, err)
	}
}
