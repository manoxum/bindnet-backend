package ways

import (
	"context"
	"net/http"
	"slices"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/sealed"
)

// acceptedTTL poupa uma leitura a base por pedido; uma mudanca esquece-a logo.
const acceptedTTL = 5 * time.Second

// Forget volta a perguntar que meios os outros nos aceitam e fecha as ligacoes
// paradas: um emparelhamento mudou ou acabou.
func (w *Ways) Forget() {
	w.mu.Lock()
	w.readAt = time.Time{}
	w.mu.Unlock()
	w.Lines.Rest()
}

// accepts sao os meios por onde o dono aceita quem usa os seus servicos.
func (w *Ways) accepts(ctx context.Context, id string) (func(string) bool, error) {
	if w.DB == nil { // sem base nao ha escolhas guardadas
		return func(string) bool { return true }, nil
	}
	w.mu.Lock()
	known, fresh := w.accepted, time.Since(w.readAt) < acceptedTTL
	w.mu.Unlock()
	if !fresh {
		started := time.Now()
		all, err := media.PeerServices(ctx, w.DB)
		if err != nil {
			return nil, err
		}
		w.mu.Lock()
		w.accepted, w.readAt = all, started
		w.mu.Unlock()
		known = all
	}
	list, said := known[id]
	return func(medium string) bool {
		if !said || medium == media.P2P { // na direta decide quem a abre: tem de a aceitar os dois
			return true
		}
		if medium == media.Network {
			return media.Direct(list)
		}
		return slices.Contains(list, medium)
	}, nil
}

// watched avisa quando o caminho serviu.
type watched struct {
	*sealed.Line
	worked func()
}

func (w watched) RoundTrip(r *http.Request) (*http.Response, error) {
	response, err := w.Line.RoundTrip(r)
	if err == nil {
		w.worked()
	}
	return response, err
}
