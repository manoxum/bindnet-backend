package folders

import (
	"context"
	"errors"
	"net/http"
	"time"

	"bindnet/backend/internal/folders/relay"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
)

// recheck: em quanto tempo acaba uma ligacao que deixou de valer sem passar por
// aqui (prazo, emparelhamento, meio ou modo da malha).
const recheck = time.Second

// errNoDirect: a pasta nao passa pelo gateway e nao ha outro caminho agora.
var errNoDirect = refusal{502, "não há caminho direto para o outro computador; o dono da pasta pode deixá-la passar pelo gateway"}

var tooMany = refusal{http.StatusTooManyRequests, "demasiadas ligações a esta pasta"}

// Dependem do caminho por onde o pedido veio: por outro ainda pode valer.
var (
	errByGateway = refusal{http.StatusForbidden, "esta pasta não passa pelo gateway"}
	errByMedium  = refusal{http.StatusForbidden, "este computador não aceita serviços por este meio"}
)

// allowed diz se esta ligacao vale agora.
func (s *Service) allowed(ctx context.Context, one *relay.Stream) error {
	f, p, err := s.find(ctx, one.Folder)
	send, receive := s.peers.Directions(ctx)
	switch {
	case err != nil || f.State != StateActive || p.ID != one.Pairing || (f.Direction == Out) != one.Incoming:
		return relay.ErrGone
	case one.Incoming && !send, !one.Incoming && !receive:
		return refusal{http.StatusForbidden, "o modo da malha não deixa usar esta pasta"}
	case one.Incoming && one.Medium == media.Gateway && !f.Gateway:
		return errByGateway
	case one.Incoming && !s.peers.AcceptsMedium(ctx, p.ID, one.Medium):
		return errByMedium
	}
	return nil
}

// Connect abre a ligacao a pasta do outro no e devolve o bilhete dela.
func (s *Service) Connect(ctx context.Context, id string) (string, error) {
	f, p, err := s.find(ctx, id)
	if err != nil {
		return "", err
	}
	one := &relay.Stream{Folder: id, Pairing: p.ID}
	if err := s.allowed(ctx, one); err != nil {
		return "", err
	}
	if !s.relay.Begin(one) {
		return "", tooMany
	}
	peer, err := s.peers.DialAny(ctx, route(f, p), "/folder/"+f.ID, relay.Upgrade, relay.TicketLife+5*time.Second)
	if err != nil {
		s.relay.Finish(one)
		if !f.Gateway && pairing.PeerStatus(err) == 0 && (errors.Is(err, pairing.ErrNotLive) || errors.Is(err, pairing.ErrNoDirect)) {
			err = errNoDirect
		}
		return "", err
	}
	return s.relay.Hand(one, peer), nil
}

// Serve atende o outro no, se a partilha valer e o programa estiver aberto.
func (s *Service) Serve(w http.ResponseWriter, r *http.Request, one *relay.Stream) {
	err := s.allowed(r.Context(), one)
	switch {
	case err != nil:
	case !s.present():
		err = relay.ErrClosed
	case !s.relay.Begin(one):
		err = tooMany
	default:
		// Revogada entre a primeira conferencia e o registo: Cut ainda nao a via.
		if err = s.allowed(r.Context(), one); err != nil {
			s.relay.Finish(one)
		} else {
			err = s.relay.Serve(w, r, one, s.wake)
		}
	}
	if err != nil {
		if err != errByGateway && err != errByMedium {
			w.Header().Set(pairing.HeaderFinal, one.Pairing) // quem liga nao tenta outro caminho
		}
		http.Error(w, err.Error(), StatusOf(err))
	}
}

// Attach entrega ao programa a ligacao do bilhete.
func (s *Service) Attach(w http.ResponseWriter, r *http.Request, ticket string) {
	s.relay.Attach(w, r, ticket)
}

// RunLoop repete os avisos de fim que nao chegaram e corta o que deixou de valer.
func (s *Service) RunLoop(ctx context.Context, interval time.Duration) {
	settle, check := time.NewTicker(interval), time.NewTicker(recheck)
	defer settle.Stop()
	defer check.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-check.C:
			// Se a base falhar a conferir, corta-se: na duvida nada passa.
			s.relay.Check(func(one *relay.Stream) bool { return s.allowed(ctx, one) == nil })
		case <-settle.C:
			go s.settle(ctx)
		}
	}
}

func (s *Service) settle(ctx context.Context) {
	if !s.settling.TryLock() {
		return
	}
	defer s.settling.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	forget(ctx, s.db, time.Now())
	folders, err := loadAll(ctx, s.db)
	if err != nil {
		return
	}
	for _, f := range folders {
		if f.Notice {
			s.sendEnd(ctx, f)
		}
	}
}

func (s *Service) sendEnd(ctx context.Context, f Folder) {
	p, err := s.peers.LiveByID(ctx, f.PairingID)
	if err == nil {
		// Uma resposta, seja qual for, ja chegou la; so a falta dela se repete.
		if err := s.send(ctx, p, Message{Action: "end", ShareID: f.ID}); err != nil && pairing.PeerStatus(err) == 0 && !errors.Is(err, errTooOld) {
			return
		}
	}
	_, _ = s.update(ctx, f.ID, func(f *Folder) error {
		f.Notice = false
		return nil
	})
}

// route escolhe por onde se liga: sem a escolha do dono, nunca pelo gateway.
func route(f Folder, p pairing.Pairing) pairing.Pairing {
	if f.Gateway {
		return p
	}
	return pairing.DirectOnly(p)
}
