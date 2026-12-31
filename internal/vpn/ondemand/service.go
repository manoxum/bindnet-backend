// Package ondemand liga um contentor de VPN quando ele e preciso e desliga-o
// depois de um tempo sem uso. Quem o arranca e o worker, pela sua lista
// fechada de contentores; o backend nunca fala com o Docker.
package ondemand

import (
	"context"
	"log"
	"net/http"
	"sync"
	"time"
)

type worker interface {
	Call(ctx context.Context, method, path string, body, dest any) error
}

const (
	// recheck e o tempo em que se confia que continua ligado sem perguntar.
	recheck = 10 * time.Second
	// startWait e o tempo maximo a espera de que responda depois de arrancar.
	startWait = 10 * time.Second
)

type Service struct {
	Name   string
	Worker worker
	// Healthy diz se o servico ja atende pedidos.
	Healthy func(context.Context) bool
	// Busy impede a paragem (ex.: ha uma ligacao de pe); pode ser nil.
	Busy func(context.Context) bool
	Idle time.Duration

	mutex   sync.Mutex
	lastUse time.Time
	holds   int
	up      bool
	checked time.Time
	now     func() time.Time
}

func (s *Service) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// Ensure regista uso e arranca o contentor se estiver parado. Uma falha so se
// regista: o pedido que vem a seguir falha por si, como com o servico em baixo.
func (s *Service) Ensure(ctx context.Context) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.lastUse = s.clock()
	if s.running(ctx) {
		return
	}
	if err := s.Worker.Call(ctx, http.MethodPost, "/containers/"+s.Name+"/start", nil, nil); err != nil {
		log.Printf("[backend] %s: o worker nao o arrancou: %v", s.Name, err)
		reportStart(s.Name, false)
		return
	}
	log.Printf("[backend] %s: arrancado a pedido", s.Name)
	deadline, cancel := context.WithTimeout(ctx, startWait)
	defer cancel()
	for !s.Healthy(deadline) {
		select {
		case <-deadline.Done():
			log.Printf("[backend] %s: arrancou mas ainda nao responde", s.Name)
			reportStart(s.Name, false)
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
	s.up, s.checked = true, s.clock()
	reportStart(s.Name, true)
}

// Running diz se o contentor esta ligado, sem o arrancar nem contar como uso.
func (s *Service) Running(ctx context.Context) bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.running(ctx)
}

// Hold impede a paragem enquanto um canal estiver aberto; devolve a libertacao.
func (s *Service) Hold() func() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.holds++
	return sync.OnceFunc(func() {
		s.mutex.Lock()
		defer s.mutex.Unlock()
		s.holds--
		s.lastUse = s.clock()
	})
}

func (s *Service) running(ctx context.Context) bool {
	if s.up && s.clock().Sub(s.checked) < recheck {
		return true
	}
	var status struct {
		Running bool `json:"running"`
	}
	err := s.Worker.Call(ctx, http.MethodGet, "/containers/"+s.Name+"/status", nil, &status)
	s.up, s.checked = err == nil && status.Running, s.clock()
	return s.up
}
