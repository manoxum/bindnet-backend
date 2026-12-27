package inbound

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"bindnet/backend/internal/pairing/agree"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/store"
)

// Passos assinados que o outro no da depois da aceitacao.

// Notice trata o aviso de que algo mudou do outro lado.
func (s *Inbound) Notice(ctx context.Context, r *http.Request, id string) int {
	p, err := store.Get(ctx, s.DB, id)
	if err != nil {
		return http.StatusNotFound
	}
	if p.State != model.StateActive || !protocol.Verified(r, p, nil) {
		return http.StatusUnauthorized
	}
	go s.Sync.SyncNow(id)
	return http.StatusNoContent
}

// Reveal recebe o numero do celular que pediu sem QR: leu a aceitacao (com o
// numero deste no) e so agora mostra o seu.
func (s *Inbound) Reveal(ctx context.Context, r *http.Request, id string, body []byte) (int, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	p, err := store.Get(ctx, s.DB, id)
	if err != nil {
		return http.StatusNotFound, err
	}
	if p.State != model.StateConfirming || p.Role != model.RoleReceiver {
		return http.StatusConflict, model.ErrConflict
	}
	if !protocol.Verified(r, p, body) {
		return http.StatusUnauthorized, errors.New("assinatura inválida")
	}
	var m protocol.RevealMessage
	if json.Unmarshal(body, &m) != nil {
		return http.StatusBadRequest, errors.New("corpo inválido")
	}
	if p.Handshake.Code != "" { // a resposta anterior perdeu-se
		return http.StatusNoContent, nil
	}
	me, err := s.Identity(ctx)
	if err != nil {
		return http.StatusServiceUnavailable, err
	}
	if err := agree.Revealed(&p, me, m.Nonce); err != nil {
		_ = store.SetState(ctx, s.DB, p.ID, model.StateCancelledRemote, err.Error())
		return http.StatusForbidden, err
	}
	if err := store.Save(ctx, s.DB, p); err != nil {
		return http.StatusInternalServerError, err
	}
	s.Emit("🤝 Confirme o código", "Compare o código com o de "+p.PeerName+" e confirme em Bindnets.", true)
	return http.StatusNoContent, nil
}

// Confirm: a pessoa do outro lado disse que o codigo e o mesmo.
func (s *Inbound) Confirm(ctx context.Context, r *http.Request, id string, body []byte) (int, error) {
	p, err := store.Get(ctx, s.DB, id)
	if err != nil {
		return http.StatusNotFound, err
	}
	if !protocol.Verified(r, p, body) {
		return http.StatusUnauthorized, errors.New("assinatura inválida")
	}
	if _, err := agree.Confirm(ctx, s.Node, id, false); errors.Is(err, model.ErrConflict) {
		return http.StatusConflict, err
	} else if err != nil {
		return http.StatusInternalServerError, err
	}
	return http.StatusNoContent, nil
}
