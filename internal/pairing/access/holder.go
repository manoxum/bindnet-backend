package access

import (
	"context"
	"errors"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/store"
)

// holderTTL poupa uma leitura a base por pedido. Uma mudanca nos emparelhamentos
// muda a versao e esquece logo tudo.
const holderTTL = 5 * time.Second

type holding struct {
	p       model.Pairing
	ok      bool
	version uint64
	until   time.Time
}

type holders struct {
	mu   sync.Mutex
	seen map[string]holding
}

func (h *holders) get(token string, version uint64, now time.Time) (holding, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	one, ok := h.seen[token]
	return one, ok && one.version == version && now.Before(one.until)
}

func (h *holders) put(token string, one holding) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.seen == nil || len(h.seen) > 1024 {
		h.seen = map[string]holding{}
	}
	h.seen[token] = one
}

// holder devolve o emparelhamento a que um token pertence. Confere-se antes de
// perguntar seja o que for ao agente: quem inventa tokens so consegue uma leitura
// a base por cada um (a chave que os confere esta la).
func (s *Gate) holder(ctx context.Context, shown credential) (model.Pairing, bool) {
	token := shown.key()
	now, version := time.Now(), s.Auth.Version()
	if one, ok := s.holders.get(token, version, now); ok {
		return one.p, one.ok
	}
	p, err := store.Get(ctx, s.DB, shown.id)
	if err != nil && !errors.Is(err, model.ErrNotFound) { // falhou a leitura: nao se guarda
		return model.Pairing{}, false
	}
	one := holding{p: p, ok: err == nil && p.Live(now) && s.proves(ctx, p, shown), version: version, until: now.Add(holderTTL)}
	s.holders.put(token, one)
	return one.p, one.ok
}

// arrivalTTL poupa uma pergunta ao agente por pedido. So se guarda o sim: uma
// ligacao acabada de abrir nao pode ser recusada pelo nao de ha pouco.
const arrivalTTL = time.Second

type arrivals struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func (a *arrivals) recent(id string, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	at, ok := a.seen[id]
	return ok && now.Sub(at) < arrivalTTL
}

func (a *arrivals) saw(id string, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.seen == nil || len(a.seen) > 1024 {
		a.seen = map[string]time.Time{}
	}
	a.seen[id] = now
}
