package meet

import (
	"context"
	"maps"
	"net/netip"
	"time"

	"bindnet/backend/internal/pairing/meet/byid"
	"bindnet/backend/internal/pairing/meet/greet"
	"bindnet/backend/internal/pairing/meet/rules"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/punch"
	"bindnet/backend/internal/pairing/reverse"
)

type hello = greet.Hello // o que cada lado diz primeiro

type closer struct{ conn *punch.Conn }

func (c closer) Close() error { c.conn.Close(); return nil }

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

// newFinder liga a procura pelo ID a este socket e a estes encontros.
func (s *Service) newFinder() *byid.Finder {
	return &byid.Finder{
		Me:  s.self,
		Via: rules.Across(s.DB, s.Via),
		Punch: func(ctx context.Context) (byid.Seeker, netip.AddrPort, error) {
			own, err := s.Look(ctx)
			if err != nil {
				return nil, own, err
			}
			socket, _, err := s.open(ctx)
			return socket, own, err
		},
		// Alguem procurou este ID: so fica a ligacao, e o pedido aceita-se no painel.
		Met: func(met byid.Met) {
			if s.unproven() >= maxStrangers {
				met.Conn.Close()
				return
			}
			s.joined(met.Conn, "", hello{Hello: met.Peer}, nil, met.Dialed)
		},
	}
}

// Invite abre a janela do QR e devolve o endereco a meter nele; "" sem internet direta.
func (s *Service) Invite(ctx context.Context) string {
	s.defaults()
	s.phones.Open()
	own, err := s.Look(ctx)
	if err != nil {
		return ""
	}
	return own.String()
}

// Show segura a janela do QR aberta, e Hide fecha-a.
func (s *Service) Show() { s.phones.Keep() }
func (s *Service) Hide() { s.phones.Close() }

func (s *Service) says(me protocol.Identity) reverse.Hello {
	return reverse.Hello{Fingerprint: me.Fingerprint, NodeName: me.NodeName, Version: s.Behind.Version, MinCompatible: s.Behind.MinCompatible}
}
