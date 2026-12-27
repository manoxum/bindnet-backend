package entry

import "sync"

// Limites de terminais abertos (os que ainda esperam aprovacao contam).
const (
	MaxOpen    = 8
	MaxPerNode = 4
)

// Slots conta os terminais abertos.
type Slots struct {
	mu    sync.Mutex
	total int
	nodes map[string]int
}

// Take reserva um lugar; release devolve-o e pode ser chamada mais de uma vez.
func (s *Slots) Take(pairing string) (release func(), ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.total >= MaxOpen || s.nodes[pairing] >= MaxPerNode {
		return nil, false
	}
	if s.nodes == nil {
		s.nodes = map[string]int{}
	}
	s.total++
	s.nodes[pairing]++
	return sync.OnceFunc(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.total--
		if s.nodes[pairing]--; s.nodes[pairing] == 0 {
			delete(s.nodes, pairing)
		}
	}), true
}
