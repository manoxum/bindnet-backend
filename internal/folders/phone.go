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

// phoneWait e menos do que o app espera por uma resposta (15 s).
const phoneWait = 10 * time.Second

var (
	errPhoneAway = refusal{http.StatusServiceUnavailable, "o celular não respondeu; abra o Bindnet nele e veja se está ligado"}
	errNoCall    = refusal{http.StatusConflict, "ninguém está à espera desta pasta"}
)

// PeerFolder e uma pasta partilhada com um celular como ele a le.
type PeerFolder struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Write     bool       `json:"write"`
	Gateway   bool       `json:"gateway"`
	State     string     `json:"state"` // pending | active
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	// Removable: e uma pen ou um disco externo; o app pode aceita-la sozinho.
	Removable bool `json:"removable,omitempty"`
}

// ForPhone diz ao celular o que este computador lhe oferece ou ja partilha com ele
// e, em mine, as pastas dele que este computador tem. O que acabou nao aparece: a
// falta dele e o aviso.
func (s *Service) ForPhone(ctx context.Context, p pairing.Pairing) (list, mine []PeerFolder, err error) {
	all, err := loadAll(ctx, s.db)
	if err != nil {
		return nil, nil, err
	}
	list, mine = []PeerFolder{}, []PeerFolder{}
	now := time.Now()
	for _, f := range all {
		if f.PairingID != p.ID {
			continue
		}
		f = f.seen(p, now)
		state := map[string]string{StatePendingOut: "pending", StatePendingIn: "pending", StateActive: "active"}[f.State]
		one := PeerFolder{f.ID, f.Name, f.Write, f.Gateway, state, f.ExpiresAt, f.Removable}
		switch {
		case state == "":
		case f.Direction == Out:
			list = append(list, one)
		default:
			mine = append(mine, one)
		}
	}
	return list, mine, nil
}

// PhoneCalls diz, sem esperar, que pastas do celular alguem esta a abrir.
func (s *Service) PhoneCalls(pairingID string) []string { return s.relay.PhoneCalls(pairingID) }

// WaitPhone espera que alguem abra uma pasta do celular e diz qual.
func (s *Service) WaitPhone(ctx context.Context, pairingID string) []string {
	timer := time.NewTimer(phoneWait)
	defer timer.Stop()
	for {
		s.mu.Lock()
		changed := s.changed
		s.mu.Unlock()
		if calls := s.relay.PhoneCalls(pairingID); len(calls) > 0 {
			return calls
		}
		select {
		case <-ctx.Done():
			return []string{}
		case <-timer.C:
			return []string{}
		case <-changed:
		}
	}
}

// connectPhone pede ao celular que venha servir a pasta e fica com a ligacao dele.
func (s *Service) connectPhone(ctx context.Context, one *relay.Stream) (string, error) {
	peer, medium, err := s.relay.Await(ctx, one, s.wake)
	s.relay.Finish(one)
	if errors.Is(err, relay.ErrClosed) {
		return "", errPhoneAway
	}
	if err != nil {
		return "", err
	}
	// Regista-se outra vez, agora com o meio, para se continuar a conferir.
	served := &relay.Stream{Folder: one.Folder, Pairing: one.Pairing, Medium: medium}
	if !s.relay.Begin(served) {
		err = tooMany
	} else if err = s.allowed(ctx, served); err != nil {
		s.relay.Finish(served)
	}
	if err != nil {
		peer.Close()
		return "", err
	}
	return s.relay.Hand(served, peer), nil
}

// phoneMedium: a pasta de um celular so passa por onde os dois a deixam passar.
func (s *Service) phoneMedium(ctx context.Context, f Folder, one *relay.Stream) error {
	switch {
	case one.Medium == "": // o celular ainda nao veio
		return nil
	case one.Medium == media.Gateway && !f.Gateway:
		return errByGateway
	case !s.peers.AcceptsMedium(ctx, f.PairingID, one.Medium):
		return errByMedium
	}
	return nil
}

// owned diz se a pasta e do proprio celular que liga.
func (s *Service) owned(ctx context.Context, one *relay.Stream) bool {
	f, p, err := s.find(ctx, one.Folder)
	return err == nil && p.Mobile && p.ID == one.Pairing && f.Direction == In
}

// answer recebe a ligacao com que o celular vem servir uma pasta sua.
func (s *Service) answer(ctx context.Context, w http.ResponseWriter, one *relay.Stream) error {
	one.Incoming = false
	if err := s.allowed(ctx, one); err != nil {
		return err
	}
	if !s.relay.Answer(w, one) {
		return errNoCall
	}
	return nil
}
