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

var errLocked = refusal{http.StatusForbidden, "a sessão está trancada: entre com o PIN ou a senha deste computador, ou peça que o autorizem"}

// Require tranca o que e daqui a quem tem de voltar a perguntar (remotecontrol/resume).
func (s *Service) Require(open func(ctx context.Context, pairing string) bool) { s.open = open }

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
	case one.Incoming && s.open != nil && !s.open(ctx, p.ID):
		return errLocked
	case !one.Incoming && p.Mobile:
		return s.phoneMedium(ctx, f, one)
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
	if p.Mobile {
		return s.connectPhone(ctx, one)
	}
	peer, err := s.peers.DialAny(ctx, route(f, p), "/folder/"+f.ID, relay.Upgrade, relay.TicketLife+5*time.Second)
	if err != nil {
		s.relay.Finish(one)
		switch {
		// Sem f.Gateway so ha caminho direto ou rede local; mantem-se exatamente como
		// estava, so com ErrNotLive/ErrNoDirect.
		case !f.Gateway && pairing.PeerStatus(err) == 0 && (errors.Is(err, pairing.ErrNotLive) || errors.Is(err, pairing.ErrNoDirect)):
			err = errNoDirect
		// Com f.Gateway o gateway tambem foi tentado: se mesmo assim nenhum caminho deu
		// resposta (PeerStatus 0 = o outro no nunca chegou a recusar) e o erro nao e ja
		// uma recusa conhecida (refusal, de quem serve), ele e que esta inalcancavel agora
		// - nao vale a pena mostrar o erro cru da ligacao (ex.: "EOF").
		case f.Gateway && pairing.PeerStatus(err) == 0 && !errors.As(err, new(refusal)):
			err = errPeerDown
		}
		return "", err
	}
	return s.relay.Hand(one, peer), nil
}

// Serve atende o outro no, se a partilha valer e o programa estiver aberto.
func (s *Service) Serve(w http.ResponseWriter, r *http.Request, one *relay.Stream) {
	mine := s.owned(r.Context(), one)
	err := s.allowed(r.Context(), one)
	switch {
	case mine:
		err = s.answer(r.Context(), w, one)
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
			if p, known := s.peers.LiveByID(r.Context(), one.Pairing); known == nil {
				w = pairing.Refusing(w, r, p) // quem liga nao tenta outro caminho
			}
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

// route escolhe por onde se liga: sem a escolha do dono, nunca pelo gateway.
func route(f Folder, p pairing.Pairing) pairing.Pairing {
	if f.Gateway {
		return p
	}
	return pairing.DirectOnly(p)
}
