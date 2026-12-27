package redemption_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"bindnet/backend/internal/hotspot/store/profilestore"
	"bindnet/backend/internal/hotspot/store/subscriptionstore"
	"bindnet/backend/internal/hotspot/vouchers"
)

// together corre n funcoes ao mesmo tempo.
func together(n int, run func(i int)) {
	var wait sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wait.Add(1)
		go func() { defer wait.Done(); <-start; run(i) }()
	}
	close(start)
	wait.Wait()
}

func TestSameCodeIsSpentOnce(t *testing.T) {
	b := newBench(t)
	basic := b.profile("Residencial", "credit", nil)
	for round := range 20 {
		code := b.voucher(basic, gigabyte, 7)
		var spent, refused atomic.Int32
		together(8, func(i int) {
			// Metade no mesmo dispositivo, metade em dispositivos diferentes.
			mac := fmt.Sprintf("bb:00:00:00:%02x:%02x", round, i%5)
			if _, err := b.redeem(code, mac, true); err == nil {
				spent.Add(1)
			} else if errors.Is(err, vouchers.ErrInvalid) {
				refused.Add(1)
			} else {
				t.Error(err)
			}
		})
		if spent.Load() != 1 || refused.Load() != 7 {
			t.Fatalf("gasto %d vezes, recusado %d", spent.Load(), refused.Load())
		}
	}
	var subscriptions, credited int
	_ = b.db.QueryRow(`SELECT count(*) FROM hotspot_device_subscriptions`).Scan(&subscriptions)
	_ = b.db.QueryRow(`SELECT count(*) FROM hotspot_device_credit_history`).Scan(&credited)
	if subscriptions != 20 || credited != 20 {
		t.Fatalf("%d subscricoes e %d creditos para 20 vouchers", subscriptions, credited)
	}
}

func TestDifferentCodesAtOnceAllCount(t *testing.T) {
	b := newBench(t)
	basic := b.profile("Residencial", "unlimited", nil)
	codes := make([]string, 8)
	for i := range codes {
		codes[i] = b.voucher(basic, 0, 7)
	}
	together(len(codes), func(i int) {
		if _, err := b.redeem(codes[i], phone, false); err != nil {
			t.Error(err)
		}
	})
	b.expect(phone, basic, 56)
}

// Renovar no instante em que o prazo acaba: quer a expiracao passe a frente,
// quer nao, ficam sempre os sete dias comprados.
func TestRenewingWhileExpiringKeepsTheTime(t *testing.T) {
	b := newBench(t)
	basic := b.profile("Residencial", "unlimited", nil)
	for range 40 {
		b.exec(`DELETE FROM hotspot_device_subscriptions`)
		b.exec(`DELETE FROM hotspot_device_info`)
		b.mustRedeem(b.voucher(basic, 0, 1), phone, false)
		b.exec(`UPDATE hotspot_device_subscriptions SET expires_at = clock_timestamp() + interval '3 milliseconds'`)
		code := b.voucher(basic, 0, 7)
		together(4, func(i int) {
			var err error
			if i == 0 {
				_, err = b.redeem(code, phone, false)
			} else {
				_, err = subscriptionstore.ExpireDue(context.Background(), b.db)
			}
			if err != nil {
				t.Error(err)
			}
		})
		if _, err := subscriptionstore.ExpireDue(context.Background(), b.db); err != nil {
			t.Fatal(err)
		}
		b.expect(phone, basic, 7)
	}
}

// Apagar o perfil a meio de um resgate: ou se apaga antes de vender, ou fica.
func TestDeletingProfileWhileRedeeming(t *testing.T) {
	b := newBench(t)
	for round := range 20 {
		basic := b.profile(fmt.Sprint("Perfil ", round), "unlimited", nil)
		code, mac := b.voucher(basic, 0, 7), fmt.Sprintf("cc:00:00:00:00:%02x", round)
		together(3, func(i int) {
			switch i {
			case 0:
				if _, err := b.redeem(code, mac, false); err != nil {
					t.Error(err)
				}
			case 1:
				if err := profilestore.DeleteProfile(b.db, basic); !errors.Is(err, profilestore.ErrInUse) {
					t.Errorf("apagou um perfil vendido: %v", err)
				}
			default:
				if _, err := subscriptionstore.Assign(b.db, "cc:00:00:00:01:00", basic); err != nil {
					t.Error(err)
				}
			}
		})
		b.expect(mac, basic, 7)
	}
}
