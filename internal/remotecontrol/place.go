package remotecontrol

// O mesmo IP publico conta como perto (remote-control.md, «Repor a sessao»), tambem para entrar com o PIN.

import (
	"context"
	"net/http"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/remotecontrol/restore"
)

// errNotNear: um PIN que de longe nem se experimenta, e por isso nao conta como tentativa.
var errNotNear = refusal{http.StatusForbidden, "este PC não o vê como perto; use a senha"}

// declared e o que quem pede com um segredo diz de si. Um Bindnet antigo ignora os dois.
type declared struct {
	// PIN: o que se escreveu tem forma de PIN. So serve para recusar sem contar.
	PIN bool `json:"pin,omitempty"`
	// PublicAddress: o IP publico de quem pede, para quando a ligacao o esconde.
	PublicAddress string `json:"publicAddress,omitempty"`
}

func (s *Service) declare(ctx context.Context, m *message, secret string) {
	if m.Proof == "" {
		return
	}
	m.PIN = validPIN(secret)
	if s.public != nil {
		m.PublicAddress = s.public.Address(ctx)
	}
}

// near: o pedido com prova veio de perto, pela rede ou pelo mesmo IP publico.
func (s *Service) near(ctx context.Context, r *http.Request, m message, p pairing.Pairing, pairings arrival) bool {
	if arrivedNear(ctx, r, p, pairings) {
		return true
	}
	return s.public != nil && samePlace(r, pairings, m.PublicAddress, s.public.Address(ctx))
}

// samePlace: nunca pelo gateway nem por um fio. A ponte do Docker esconde a origem e nao vale por si:
// ai conta o que o outro declara, que um no comprometido pode inventar; o limite de tentativas trava-o.
func samePlace(r *http.Request, pairings arrival, claimed, own string) bool {
	source := protocol.RequestSource(r)
	return source != "" && !pairings.Tunnelled(r) && restore.SamePublic(restore.Observed(source), claimed, own)
}
