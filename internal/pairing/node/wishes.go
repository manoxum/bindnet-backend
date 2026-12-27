package node

import (
	"sync"

	"bindnet/backend/internal/pairing/model"
)

// Wishes: o que cada celular disse querer no pedido de emparelhar, ate alguem decidir.
// So em memoria: se o servidor reiniciar, o pedido aparece depois, para confirmar.
type Wishes struct {
	mu  sync.Mutex
	all map[string]model.Wish
}

// Keep guarda o desejo; os pedidos por decidir sao poucos e os antigos saem.
func (w *Wishes) Keep(id string, wish model.Wish) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.all == nil || len(w.all) >= maxWishes {
		w.all = map[string]model.Wish{}
	}
	w.all[id] = wish
}

// Of devolve o desejo de um pedido por decidir; nil se nao disse nada.
func (w *Wishes) Of(id string) *model.Wish {
	w.mu.Lock()
	defer w.mu.Unlock()
	if wish, ok := w.all[id]; ok {
		return &wish
	}
	return nil
}

const maxWishes = 64
