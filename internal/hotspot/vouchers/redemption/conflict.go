package redemption

import (
	"fmt"
	"time"

	"bindnet/backend/internal/hotspot/credit/ledger"
	"bindnet/backend/internal/hotspot/store/limitstore"
	"bindnet/backend/internal/hotspot/store/profilestore"
	"bindnet/backend/internal/hotspot/store/subscriptionstore"
)

// Conflict: o voucher troca o perfil em vigor e falta a pessoa confirmar. O
// codigo continua por gastar.
type Conflict struct {
	Kind               string     `json:"conflict"` // "profile_switch"
	Message            string     `json:"message"`
	CurrentProfileName string     `json:"currentProfileName"`
	TargetProfileName  string     `json:"targetProfileName"`
	CurrentExpiresAt   *time.Time `json:"currentExpiresAt"` // nil = sem prazo
	TargetExpiresAt    *time.Time `json:"targetExpiresAt"`  // se confirmar agora
	Warnings           []string   `json:"warnings"`
}

func (c *Conflict) Error() string { return c.Message }

func newConflict(current, target profilestore.Profile, sub *subscriptionstore.Subscription, account ledger.Account, end *time.Time) *Conflict {
	c := &Conflict{
		Kind: "profile_switch", CurrentProfileName: current.Name, TargetProfileName: target.Name, TargetExpiresAt: end,
		Message:  fmt.Sprintf("este voucher troca o perfil %s por %s: confirme a troca para o usar", current.Name, target.Name),
		Warnings: []string{},
	}
	if sub != nil {
		c.CurrentExpiresAt = sub.ExpiresAt
		if sub.ExpiresAt != nil {
			c.Warnings = append(c.Warnings, "O tempo que falta da subscrição atual perde-se.")
		}
	}
	if current.LimitType == limitstore.LimitTypeCredit && account.BalanceBytes > 0 {
		if target.LimitType == limitstore.LimitTypeCredit {
			c.Warnings = append(c.Warnings, "O saldo de crédito atual mantém-se e soma ao do voucher.")
		} else {
			c.Warnings = append(c.Warnings, "O saldo de crédito atual fica guardado, mas não conta enquanto usar o novo perfil.")
		}
	}
	return c
}
