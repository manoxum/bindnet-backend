package folders

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"

	"bindnet/backend/internal/folders/relay"
	"bindnet/backend/internal/pairing"
)

// Peers e o que se usa dos emparelhamentos.
type Peers interface {
	LiveByID(ctx context.Context, id string) (pairing.Pairing, error)
	List(ctx context.Context) ([]pairing.Public, error)
	CallPeer(ctx context.Context, p pairing.Pairing, method, suffix string, body, out any) error
	DialAny(ctx context.Context, p pairing.Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, error)
	AcceptsMedium(ctx context.Context, id, medium string) bool
	Directions(ctx context.Context) (send, receive bool)
	Notify(title, message string, external bool)
}

// Service junta as partilhas aos emparelhamentos e as ligacoes aos programas.
type Service struct {
	db    *sql.DB
	peers Peers
	relay *relay.Relay
	open  func(ctx context.Context, pairing string) bool // nil: nada a perguntar (ver Require)

	// saving protege ler-decidir-gravar; nunca se fala com o outro no com ele.
	saving   sync.Mutex
	settling sync.Mutex

	mu      sync.Mutex
	changed chan struct{} // fecha-se a cada mudanca
	status  json.RawMessage
	seenAt  time.Time
	polls   int       // pedidos do programa a espera agora
	pollAt  time.Time // fim do ultimo
	choose  int64     // o painel pediu para se escolher uma pasta no computador
	// chooseFor: a partilha cujo sitio se escolhe; vazio e partilhar uma pasta nova.
	chooseFor string
}

// NewService monta as pastas partilhadas.
func NewService(db *sql.DB, peers Peers) *Service {
	return &Service{db: db, peers: peers, changed: make(chan struct{}), relay: relay.New()}
}

func (s *Service) wake() {
	s.mu.Lock()
	defer s.mu.Unlock()
	close(s.changed)
	s.changed = make(chan struct{})
}

// errChanged: a partilha mudou enquanto se falava com o outro no.
var errChanged = errors.New("esta partilha mudou entretanto; tente de novo")

// All le as partilhas como valem agora.
func (s *Service) All(ctx context.Context) ([]Folder, map[string]pairing.Pairing, error) {
	folders, err := loadAll(ctx, s.db)
	if err != nil {
		return nil, nil, err
	}
	list, err := s.peers.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	pairings, now := map[string]pairing.Pairing{}, time.Now()
	for _, p := range list {
		pairings[p.ID] = p.Pairing
	}
	for i, f := range folders {
		folders[i] = f.seen(pairings[f.PairingID], now)
	}
	return folders, pairings, nil
}

// find devolve uma partilha e o emparelhamento dela, vivo.
func (s *Service) find(ctx context.Context, id string) (Folder, pairing.Pairing, error) {
	f, err := load(ctx, s.db, id)
	if err != nil {
		return f, pairing.Pairing{}, err
	}
	p, err := s.peers.LiveByID(ctx, f.PairingID)
	if err != nil {
		return f, p, err
	}
	return f.seen(p, time.Now()), p, nil
}

// update rele a partilha, aplica change e grava. change devolve um erro para
// desistir.
func (s *Service) update(ctx context.Context, id string, change func(f *Folder) error) (Folder, error) {
	s.saving.Lock()
	defer s.saving.Unlock()
	f, err := load(ctx, s.db, id)
	if err != nil {
		return f, err
	}
	if err := change(&f); err != nil {
		return f, err
	}
	if err := save(ctx, s.db, f); err != nil {
		return f, err
	}
	if f.State != StateActive {
		s.relay.Cut(id)
	}
	s.wake()
	return f, nil
}

// create guarda uma partilha nova, com um limite por no.
func (s *Service) create(ctx context.Context, f Folder) error {
	s.saving.Lock()
	defer s.saving.Unlock()
	existing, err := loadAll(ctx, s.db)
	if err != nil {
		return err
	}
	open, total := 0, 0
	for _, one := range existing {
		if one.ID == f.ID {
			return errChanged
		}
		if one.PairingID == f.PairingID {
			total++
			if one.open() {
				open++
			}
		}
	}
	if open >= maxOpen || total >= maxKept {
		return errors.New("já há demasiadas pastas partilhadas com este nó")
	}
	if err := save(ctx, s.db, f); err != nil {
		return err
	}
	s.wake()
	return nil
}
