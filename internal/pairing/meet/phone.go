package meet

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/netip"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/punch"
	"bindnet/backend/internal/pairing/reverse"
)

const (
	helloWait = 5 * time.Second
	maxHello  = 4 << 10
)

// hello e a primeira coisa que cada lado diz. Wants: a pessoa deste lado tambem pediu.
type hello struct {
	reverse.Hello
	Wants bool `json:"wants,omitempty"`
	// Phone: e um telefone. So pede; nao recebe pedidos nem se prova pelo TLS.
	Phone bool `json:"phone,omitempty"`
}

type closer struct{ conn *punch.Conn }

func (c closer) Close() error { c.conn.Close(); return nil }

func exchange(ctx context.Context, conn *punch.Conn, mine hello, first bool) (peer hello, err error) {
	open := conn.Accept
	if first {
		open = conn.Open
	}
	stream, err := open(ctx)
	if err != nil {
		return peer, err
	}
	defer stream.Close()
	_ = stream.SetDeadline(time.Now().Add(helloWait))
	say := func() error { return json.NewEncoder(stream).Encode(mine) }
	hear := func() error { return json.NewDecoder(io.LimitReader(stream, maxHello)).Decode(&peer) }
	steps := []func() error{hear, say}
	if first {
		steps = []func() error{say, hear}
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return peer, err
		}
	}
	if !protocol.FingerprintPattern.MatchString(peer.Fingerprint) {
		return peer, model.ErrNotFound
	}
	peer.NodeName = model.CleanName(peer.NodeName)
	return peer, nil
}

const (
	reload   = 5 * time.Second
	pokeEach = 5 * time.Second
	// lastWord: terminado o emparelhamento, o telefone ainda ouve a recusa assinada.
	lastWord   = 30 * time.Second
	phoneWaits = "telefone ligado; peça agora o emparelhamento no telefone"
)

// PhoneAsked: com o QR a mostra chegou o pedido de um telefone. Fecha-se a janela e
// passa-se a ouvir as batidas dele.
func (s *Service) PhoneAsked(id string) {
	if !s.phones.Showing() {
		return
	}
	s.phones.Close()
	s.keepPhone(id, netip.AddrPort{})
}

// keepPhone guarda o telefone; um endereco vazio nao apaga o que ja se sabia.
func (s *Service) keepPhone(id string, at netip.AddrPort) {
	s.defaults()
	s.save(func(k *kept) bool {
		old, known := k.Phones[id]
		if !at.IsValid() {
			at = old
		}
		k.Phones[id] = at
		return !known || old != at || k.Port != s.kept.Port
	})
}

// phoneLink marca de quem e a ligacao; a anterior do mesmo telefone fecha-se.
func (s *Service) phoneLink(l *link, id string) {
	if id == "" || !l.peer.Phone {
		return
	}
	s.mu.Lock()
	l.phone = id
	for other := range s.links {
		if other != l && other.phone == id {
			go other.conn.Close()
		}
	}
	s.mu.Unlock()
	s.keepPhone(id, l.conn.Remote())
}

func (s *Service) loadPhones(ctx context.Context) {
	s.mu.Lock()
	known := maps.Clone(s.kept.Phones)
	s.mu.Unlock()
	if gone := s.phones.Reload(ctx, s.DB, known); len(gone) > 0 {
		s.save(func(k *kept) bool {
			for _, id := range gone {
				delete(k.Phones, id)
			}
			return true
		})
	}
}

// pokePhones abre o NAT deste lado para o ultimo endereco de cada telefone sem ligacao:
// sem isso, a maior parte dos routers nao o deixava voltar. Nada se passa a esperar de la.
func (s *Service) pokePhones() {
	if !s.phones.Any() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.socket == nil {
		return
	}
	linked := map[string]bool{}
	for l := range s.links {
		linked[l.phone] = true
	}
	for id, at := range s.kept.Phones {
		if at.IsValid() && !linked[id] {
			s.socket.Poke(at)
		}
	}
}
