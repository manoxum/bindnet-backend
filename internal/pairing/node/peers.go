package node

import (
	"context"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/store"
)

// API usada por outros pacotes que falam com o outro Bindnet por um
// emparelhamento ativo (ex.: troca de ficheiros).

// LiveByID devolve o emparelhamento se estiver ativo e dentro da validade.
func (s *Node) LiveByID(ctx context.Context, id string) (model.Pairing, error) {
	if !protocol.UUIDPattern.MatchString(id) {
		return model.Pairing{}, model.ErrNotLive
	}
	p, err := store.Get(ctx, s.DB, id)
	if err != nil || !p.Live(time.Now()) || p.SharedKey == "" {
		return model.Pairing{}, model.ErrNotLive
	}
	return p, nil
}

// SignedLive confere um pedido assinado vindo de um no com emparelhamento vivo.
func (s *Node) SignedLive(r *http.Request, id string, body []byte) (model.Pairing, error) {
	p, err := s.LiveByID(r.Context(), id)
	if err != nil || !protocol.Verified(r, p, body) {
		return model.Pairing{}, model.ErrNotLive
	}
	return p, nil
}
