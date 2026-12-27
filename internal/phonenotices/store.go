package phonenotices

import (
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	maxPhones = 16
	// Um celular que se calou não deixa o que lá estava para sempre.
	keepFor = 24 * time.Hour
)

type phone struct {
	name     string
	rev      string
	notices  []Notice
	orders   []*order
	received time.Time
}

// Store guarda, só em memória, o último retrato de cada celular e o que se lhe pediu.
type Store struct {
	mu     sync.Mutex
	phones map[string]*phone
	now    func() time.Time
}

// NewStore começa vazio: um reinício esquece tudo, e o celular volta a enviar.
func NewStore() *Store { return &Store{phones: map[string]*phone{}, now: time.Now} }

// Put troca o retrato do celular e devolve o que ele ainda tem por fazer.
func (s *Store) Put(id, name string, snapshot Snapshot) []Order {
	s.mu.Lock()
	defer s.mu.Unlock()
	rev := clean(snapshot.Rev, 64)
	if rev == "" {
		delete(s.phones, id)
		return []Order{}
	}
	p := s.phones[id]
	if p == nil {
		if len(s.phones) >= maxPhones {
			return []Order{}
		}
		p = &phone{}
		s.phones[id] = p
	}
	p.name, p.rev, p.notices, p.received = name, rev, accepted(snapshot.Notices), s.now()
	p.finish(snapshot.Done)
	return p.pending(s.now())
}

// Hint é o que o celular lê na lista de ficheiros, para saber se tem de voltar a enviar.
type Hint struct {
	Rev     string `json:"rev"`
	Pending bool   `json:"pending"`
}

func (s *Store) Hint(id string) Hint {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.phones[id]
	if p == nil {
		return Hint{}
	}
	return Hint{Rev: p.rev, Pending: len(p.pending(s.now())) > 0}
}

// View é um celular como o painel o vê.
type View struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	UpdatedAt time.Time   `json:"updatedAt"`
	Notices   []Notice    `json:"notices"`
	Orders    []OrderView `json:"orders"`
}

// Views devolve os celulares por nome, com os avisos como o celular os ordenou.
func (s *Store) Views() []View {
	s.mu.Lock()
	defer s.mu.Unlock()
	views := []View{}
	for id, p := range s.phones {
		views = append(views, View{ID: id, Name: p.name, UpdatedAt: p.received, Notices: slices.Clone(p.notices), Orders: p.view(s.now())})
	}
	slices.SortFunc(views, func(a, b View) int { return strings.Compare(a.Name+a.ID, b.Name+b.ID) })
	return views
}

// IDs são os celulares de quem há alguma coisa guardada.
func (s *Store) IDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]string, 0, len(s.phones))
	for id := range s.phones {
		ids = append(ids, id)
	}
	return ids
}

// Drop esquece já tudo o que é deste celular.
func (s *Store) Drop(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.phones, id)
}

// Expire esquece os retratos velhos.
func (s *Store) Expire() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, p := range s.phones {
		if s.now().Sub(p.received) > keepFor {
			delete(s.phones, id)
		}
	}
}
