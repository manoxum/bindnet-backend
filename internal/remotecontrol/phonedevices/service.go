package phonedevices

import (
	"context"
	"database/sql"
	"encoding/json"
	"sync"
	"time"

	"bindnet/backend/internal/pairing"
)

// Peers e o que se usa dos emparelhamentos.
type Peers interface {
	List(ctx context.Context) ([]pairing.Public, error)
	Notify(title, message string, external bool)
}

type slot struct{ pairing, device string }

// Service guarda as autorizacoes e o que o agente conta do uso delas.
type Service struct {
	db    *sql.DB
	peers Peers
	// wake avisa quem entrega a lista ao agente: retirar uma autorizacao vale ja.
	wake func()

	// saving protege ler-decidir-gravar.
	saving sync.Mutex

	mu    sync.Mutex
	turns map[slot]turns
	uses  map[slot]use
	seen  map[string]map[string]json.RawMessage
	// support e o que falta neste computador, dito pelo agente.
	support json.RawMessage
	seenAt  time.Time
}

func New(db *sql.DB, peers Peers, wake func()) *Service {
	return &Service{db: db, peers: peers, wake: wake, turns: map[slot]turns{}, uses: map[slot]use{}}
}

// phone devolve o celular emparelhado com este identificador.
func (s *Service) phone(ctx context.Context, id string) (pairing.Pairing, error) {
	pairings, err := s.peers.List(ctx)
	if err != nil {
		return pairing.Pairing{}, err
	}
	for _, view := range pairings {
		if view.ID == id && view.Mobile && view.Live(time.Now()) {
			return view.Pairing, nil
		}
	}
	return pairing.Pairing{}, pairing.ErrNotFound
}

// update rele a autorizacao, aplica change e grava; change devolve um erro para desistir.
func (s *Service) update(ctx context.Context, at slot, change func(g *Grant, now time.Time) error) (Grant, error) {
	s.saving.Lock()
	defer s.saving.Unlock()
	g, err := load(ctx, s.db, at)
	if err != nil {
		return Grant{}, err
	}
	now := time.Now()
	before := g.ID
	if err := change(&g, now); err != nil {
		return Grant{}, err
	}
	if err := save(ctx, s.db, at, g); err != nil {
		return Grant{}, err
	}
	if g.ID != before {
		s.forget(at)
	}
	s.wake()
	return g.at(now), nil
}

// forget: o que se fez com a autorizacao anterior nao conta para a nova.
func (s *Service) forget(at slot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.uses, at)
	// Os contadores nunca voltam atras: o agente podia tomar um antigo por novo.
	turn := s.turns[at]
	turn.wish = Wish{Turn: turn.wish.Turn, Quality: turn.wish.Quality, Facing: turn.wish.Facing}
	s.turns[at] = turn
}

// Cards sao as ligacoes que o agente aceita agora, por emparelhamento. display diz
// por que meios cada um pode mostrar imagem aqui.
func (s *Service) Cards(ctx context.Context, live []pairing.Pairing, display map[string][]string) (map[string][]Card, error) {
	grants, err := loadAll(ctx, s.db)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cards, now := map[string][]Card{}, time.Now()
	for _, p := range live {
		for _, device := range devices {
			at := slot{p.ID, device}
			g, found := grants[at]
			if found && g.at(now).State == StateActive && p.Mobile && p.SharedKey != "" && p.Live(now) {
				cards[p.ID] = append(cards[p.ID], newCard(p, device, g, display[p.ID], s.turns[at]))
			}
		}
	}
	return cards, nil
}
