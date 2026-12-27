package inbound

import (
	"context"
	"errors"
	"net/http"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/store"
)

// ended diz em que acaba cada estado quando o outro lado desiste. Com chave
// combinada so se ouve quem a prova; antes disso basta o id do pedido, que so os
// dois conhecem. Cancelar e revogar valem o mesmo a meio da confirmacao: um dos
// lados pode ja estar ativo e o outro ainda nao.
func ended(p model.Pairing, action string) (state string, signed bool) {
	switch {
	case p.State == model.StatePendingOut && action == "decline":
		return model.StateDeclinedRemote, false
	case p.State == model.StatePendingIn && action == "cancel":
		return model.StateCancelledRemote, false
	case p.State == model.StateConfirming && action != "decline":
		return model.StateCancelledRemote, true
	case p.State == model.StateActive && action != "decline":
		return model.StateRevokedRemote, true
	}
	return "", false
}

// End aplica um fim vindo do outro lado (recusa, cancelamento ou revogacao).
func (s *Inbound) End(ctx context.Context, r *http.Request, id, action string, body []byte) (int, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	p, err := store.Get(ctx, s.DB, id)
	if err != nil {
		return http.StatusNotFound, err
	}
	state, signed := ended(p, action)
	if state == "" {
		return http.StatusNoContent, nil // ja terminado deste lado: nada a fazer
	}
	if signed && !protocol.Verified(r, p, body) {
		return http.StatusUnauthorized, errors.New("assinatura inválida")
	}
	if err := store.SetState(ctx, s.DB, p.ID, state, ""); err != nil {
		return http.StatusInternalServerError, err
	}
	s.Changed()
	return http.StatusNoContent, nil
}
