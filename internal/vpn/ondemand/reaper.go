package ondemand

import (
	"context"
	"log"
	"net/http"
	"time"
)

// Run desliga o contentor quando passa Idle sem uso, canais abertos nem
// trabalho proprio. O primeiro prazo conta a partir do arranque do backend.
func (s *Service) Run(ctx context.Context, every time.Duration) {
	s.mutex.Lock()
	s.lastUse = s.clock()
	s.mutex.Unlock()
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.Reap(ctx)
		}
	}
}

// Reap para o contentor se ninguem precisar dele agora.
func (s *Service) Reap(ctx context.Context) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.holds > 0 || s.clock().Sub(s.lastUse) < s.Idle || !s.running(ctx) {
		return
	}
	if s.Busy != nil && s.Busy(ctx) {
		s.lastUse = s.clock()
		return
	}
	if err := s.Worker.Call(ctx, http.MethodPost, "/containers/"+s.Name+"/stop", nil, nil); err != nil {
		log.Printf("[backend] %s: o worker nao o parou: %v", s.Name, err)
		return
	}
	s.up = false
	log.Printf("[backend] %s: parado por falta de uso", s.Name)
	reportStop(s.Name)
}
