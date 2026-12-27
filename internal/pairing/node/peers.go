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

// RefuseEnded marca a recusa status com a prova de que e deste no, quando o pedido
// vem de um emparelhamento que ja acabou ou ainda nao comecou. Sem ela, quem
// pergunta nao distinguia o fim de um servidor do gateway a inventa-lo.
func (s *Node) RefuseEnded(w http.ResponseWriter, r *http.Request, id string, status int) {
	if !protocol.UUIDPattern.MatchString(id) {
		return
	}
	p, err := store.Get(r.Context(), s.DB, id)
	if err == nil && !p.Live(time.Now()) && protocol.Verified(r, p, nil) {
		protocol.Refuse(w, r, p, status)
	}
}

// SignedLive confere um pedido assinado vindo de um no com emparelhamento vivo.
func (s *Node) SignedLive(r *http.Request, id string, body []byte) (model.Pairing, error) {
	p, err := s.LiveByID(r.Context(), id)
	if err != nil || !protocol.Verified(r, p, body) {
		return model.Pairing{}, model.ErrNotLive
	}
	return p, nil
}
