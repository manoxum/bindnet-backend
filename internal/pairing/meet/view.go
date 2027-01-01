package meet

import (
	"context"
	"errors"
	"log"
	"net/netip"
	"time"

	"bindnet/backend/internal/pairing/meet/byid"
	"bindnet/backend/internal/pairing/meet/notes"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/path"
	"bindnet/backend/internal/pairing/reverse"
)

// Estados de um encontro, tal como o painel os mostra.
const (
	Seeking  = "seeking"  // a bater a porta do outro
	Sending  = "sending"  // ligados; o pedido vai a caminho
	Asked    = "asked"    // este no pediu, e o outro tem de aceitar
	Received = "received" // o outro pediu, e aceita-se aqui
	Linked   = "linked"   // ja estavam emparelhados: ha ligacao direta outra vez
	Failed   = "failed"
)

// Discoverable diz se este Bindnet se deixa encontrar pelo ID na internet, e
// SetDiscoverable muda-o (Run apanha a mudanca em segundos).
func (s *Service) Discoverable(ctx context.Context) bool { return byid.Enabled(ctx, s.DB) }

// Helps: com isso e a internet direta ligados, ajuda tambem outros a encontrarem-se (meet/via).
func (s *Service) Helps(ctx context.Context) bool {
	server, err := s.Server(ctx)
	return err == nil && server != "" && s.Discoverable(ctx)
}

func (s *Service) SetDiscoverable(ctx context.Context, on bool) error {
	return byid.SetEnabled(ctx, s.DB, on)
}

type View = notes.View

type meeting struct {
	View
	at     netip.AddrPort
	byID   string // o ID procurado na DHT; "" num endereco colado
	terms  model.Terms
	cancel context.CancelFunc
	// symmetric: o NAT deste computador da outra porta a cada destino.
	symmetric bool
	ended     time.Time
	log       *path.Log
}

// end acaba a procura; com s.mu.
func (m *meeting) end(state, message string) {
	m.State, m.Message, m.ended = state, message, time.Now()
	m.cancel()
}

// StartByID procura o Bindnet de id na DHT publica e pede-lhe o emparelhamento.
func (s *Service) StartByID(ctx context.Context, id string, terms model.Terms) (View, error) {
	if err := terms.Validate(); err != nil {
		return View{}, err
	}
	s.defaults()
	if _, err := s.Look(ctx); errors.Is(err, ErrOff) || err != nil && s.Via == nil { // sem UDP ainda ha a malha
		return View{}, err
	}
	searching, cancel := context.WithTimeout(context.Background(), patience)
	m := &meeting{View: View{ID: model.NewID(), Address: id, State: Seeking}, terms: terms, cancel: cancel, byID: id, log: path.Started(ctx)}
	s.mu.Lock()
	defer s.mu.Unlock()
	if l := s.linkedTo(id); l != nil { // ja se chega la: nao ha o que procurar
		m.PeerName, m.PairingID = l.peer.NodeName, l.id
		m.end(Linked, "")
		s.meetings[m.ID] = m
		return m.View, nil
	}
	active := 0
	for old, one := range s.meetings {
		switch {
		case one.State == Seeking && one.byID == id:
			one.end(Failed, "recomeçada")
			delete(s.meetings, old)
		case one.State == Seeking:
			active++
		case time.Since(one.ended) > history:
			delete(s.meetings, old)
		}
	}
	if active >= maxMeetings {
		cancel()
		return View{}, notes.ErrTooMany
	}
	s.meetings[m.ID] = m
	go s.searchByID(searching, m)
	go s.checkNAT(searching, m)
	return m.View, nil
}

func (s *Service) searchByID(ctx context.Context, m *meeting) {
	met, err := s.finder.Find(path.With(ctx, m.log), m.byID, func(step string) { s.change(m, func() { m.Message = step }) })
	if err != nil {
		s.change(m, func() {
			text := err.Error()
			if errors.Is(err, context.DeadlineExceeded) {
				text = notes.Nobody(m.Message, m.symmetric)
				log.Printf("[backend] pelo ID: 5 minutos sem resultado; último passo: %s", m.Message)
			}
			m.log.Way().Record("pedido não entregue")
			m.end(Failed, text)
		})
		return
	}
	s.mu.Lock()
	wanted := m.State == Seeking
	m.at = met.Conn.Remote()
	s.mu.Unlock()
	if !wanted {
		met.Conn.Close()
		return
	}
	me, err := s.Identity(ctx)
	if err != nil {
		met.Conn.Close()
		return
	}
	// Procurando-se os dois, segue um so pedido (ver joined).
	s.joined(met.Conn, me.Fingerprint, hello{Hello: met.Peer, Wants: met.Both}, m, met.Dialed)
}

// searching: ha uma procura pelo ID; com s.mu.
func (s *Service) searching() bool {
	for _, m := range s.meetings {
		if m.State == Seeking && m.byID != "" {
			return true
		}
	}
	return false
}

func (s *Service) self(ctx context.Context) (reverse.Hello, error) {
	me, err := s.Identity(ctx)
	if err != nil {
		return reverse.Hello{}, err
	}
	return s.says(me), nil
}
