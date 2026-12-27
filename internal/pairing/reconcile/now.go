package reconcile

import (
	"context"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/store"
)

// syncing evita sincronizacoes simultaneas do mesmo emparelhamento (um aviso
// do outro lado em cima do ciclo periodico). O valor diz se chegou outro aviso
// entretanto: a sincronizacao em curso pode ja ter lido o estado antigo, e um
// acesso retirado nao pode esperar pelo ciclo seguinte.
type syncing struct {
	mu      sync.Mutex
	running map[string]bool
}

// begin informa se e a vez deste aviso; senao deixa-o marcado para repetir.
func (s *syncing) begin(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, busy := s.running[id]; busy {
		s.running[id] = true
		return false
	}
	if s.running == nil {
		s.running = map[string]bool{}
	}
	s.running[id] = false
	return true
}

// again informa se e preciso repetir; senao termina.
func (s *syncing) again(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running[id] {
		s.running[id] = false
		return true
	}
	delete(s.running, id)
	return false
}

// SyncNow sincroniza um emparelhamento ja, fora do ciclo periodico.
func (s *Reconciler) SyncNow(id string) {
	if !s.syncing.begin(id) {
		return
	}
	s.syncOne(id)
	for s.syncing.again(id) {
		s.syncOne(id)
	}
}

func (s *Reconciler) syncOne(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, err := store.Get(ctx, s.DB, id)
	if err != nil {
		return
	}
	if s.syncPairing(ctx, p) {
		s.Changed()
	}
}
