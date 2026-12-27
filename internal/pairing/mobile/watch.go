package mobile

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"
)

const (
	watchHold  = 10 * time.Second // abaixo do limite de 15 s de quem espera
	watchPause = 500 * time.Millisecond
)

// Watch segura o pedido assinado de um celular ate mudar o que ele pode usar: e
// assim que uma revogacao feita aqui corta as ligacoes que ele ja tem abertas. Ele
// diz a ultima marca que viu; so pergunta enquanto tem servicos abertos.
func (s *Phones) Watch(w http.ResponseWriter, r *http.Request, id string, body []byte) (int, error) {
	p, err := store.Get(r.Context(), s.DB, id)
	if err != nil {
		return http.StatusNotFound, err
	}
	if !p.Mobile || !protocol.Verified(r, p, body) {
		return http.StatusUnauthorized, model.ErrNotLive
	}
	var asked protocol.WatchMessage
	if err := json.Unmarshal(body, &asked); err != nil {
		return http.StatusBadRequest, err
	}
	until := time.Now().Add(watchHold)
	mark := s.mark(r.Context(), p)
	for mark == asked.Mark && time.Now().Before(until) {
		select {
		case <-r.Context().Done():
			return http.StatusRequestTimeout, r.Context().Err()
		case <-time.After(watchPause):
		}
		if now, err := store.Get(r.Context(), s.DB, id); err == nil {
			mark = s.mark(r.Context(), now)
		}
	}
	protocol.WriteSigned(w, r, p, protocol.WatchMessage{Mark: mark})
	return http.StatusOK, nil
}

// mark resume o que o celular pode usar agora, sem o dizer.
func (s *Phones) mark(ctx context.Context, p model.Pairing) string {
	services := p.OfferServices
	if p.OfferAll {
		services, _ = s.Offerable(ctx, p, true, nil)
	}
	return signing.Mark(p.Status(time.Now()), strconv.FormatBool(p.OfferEnabled && s.MeshMode(ctx).CanSend()), strings.Join(services, ","))
}
