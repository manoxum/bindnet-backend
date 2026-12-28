package behind

import (
	"context"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/store"
)

const (
	// waiting ligacoes por no: chegam para os primeiros pedidos de uma pagina enquanto
	// se abrem outras, e cada uma que se usa e logo substituida.
	waiting   = 3
	lookEvery = time.Second
	openWait  = 6 * time.Second
	firstRest = 2 * time.Second
	longRest  = time.Minute
	renew     = 5 * time.Minute
)

// keeper conta as ligacoes em espera e o descanso depois de uma falha.
type keeper struct {
	mu    sync.Mutex
	open  map[string]int
	rests map[string]rest
}

type rest struct {
	until time.Time
	size  time.Duration
}

// reserve diz se falta uma ligacao para este no (ha no maximo limit), e conta-a ja.
func (k *keeper) reserve(id string, limit int, now time.Time) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.open == nil {
		k.open, k.rests = map[string]int{}, map[string]rest{}
	}
	if k.open[id] >= limit || now.Before(k.rests[id].until) {
		return false
	}
	k.open[id]++
	return true
}

func (k *keeper) release(id string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.open[id]--; k.open[id] <= 0 {
		delete(k.open, id)
	}
}

// failed dobra o descanso ate longRest; worked esquece-o.
func (k *keeper) failed(id string, now time.Time) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if now.Before(k.rests[id].until) {
		return // outra tentativa da mesma vez ja o contou
	}
	size := min(max(2*k.rests[id].size, firstRest), longRest)
	k.rests[id] = rest{now.Add(size), size}
}

func (k *keeper) worked(id string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.rests, id)
}

// Prune fecha as ligacoes em espera de quem ja nao tem emparelhamento: revogado, apagado ou
// fora do prazo. Chama-se a cada mudanca, e de segundo a segundo pelos prazos.
func (s *Behind) Prune(ctx context.Context) {
	if all, err := store.List(ctx, s.DB); err == nil {
		s.prune(all)
	}
}

func (s *Behind) prune(all []model.Pairing) {
	live := map[string]bool{}
	for _, p := range all {
		live[p.ID] = p.Live(time.Now())
	}
	s.Ways.Reverse.Keep(func(id string) bool { return live[id] })
}
