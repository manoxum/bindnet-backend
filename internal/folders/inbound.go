package folders

import (
	"context"
	"errors"
	"net/http"
	"time"

	"bindnet/backend/internal/folders/relay"
	"bindnet/backend/internal/pairing"
)

// refusal e uma recusa, com o estado HTTP.
type refusal struct {
	status int
	reason string
}

func (r refusal) Error() string { return r.reason }

// Uma partilha so
// responde ao no com quem foi feita.
// Receive trata uma mensagem ja autenticada do outro no.
func (s *Service) Receive(ctx context.Context, p pairing.Pairing, m Message) error {
	gone := refusal{http.StatusGone, "esta partilha já não existe"}
	if !idPattern.MatchString(m.ShareID) {
		return refusal{http.StatusBadRequest, "partilha inválida"}
	}
	if m.Action == "offer" {
		// So computador para celular: nada aqui sabe montar a pasta de um celular.
		if p.Mobile {
			return refusal{http.StatusForbidden, "um celular ainda não pode partilhar pastas"}
		}
		return s.offered(ctx, p, m)
	}
	title, text := "", ""
	_, err := s.update(ctx, m.ShareID, func(f *Folder) error {
		if f.PairingID != p.ID {
			return gone
		}
		switch m.Action {
		case "accept":
			if f.Direction != Out || f.State != StatePendingOut && f.State != StateActive {
				return gone
			}
			if f.State == StatePendingOut {
				f.activate(time.Now())
				title, text = "Pasta aceite", p.PeerName+" aceitou a pasta «"+f.Name+"»."
			}
		case "end":
			switch f.State {
			case StatePendingOut:
				title, text = "Pasta recusada", p.PeerName+" recusou a pasta «"+f.Name+"»."
				f.State = StateDeclined
			case StatePendingIn, StateActive:
				title, text = "Pasta encerrada", p.PeerName+" deixou de partilhar a pasta «"+f.Name+"»."
				if f.Direction == Out {
					text = p.PeerName + " já não usa a pasta «" + f.Name + "»."
				}
				f.State = StateEnded
			}
			f.Linked, f.Notice = false, false
		case "route":
			if f.Direction != In || !f.open() {
				return gone
			}
			f.Gateway = m.Gateway
			return nil // nao mexe no estado nem nos avisos por entregar
		default:
			return refusal{http.StatusBadRequest, "ação desconhecida"}
		}
		return nil
	})
	if errors.Is(err, pairing.ErrNotFound) {
		return gone
	}
	if err == nil && title != "" {
		s.peers.Notify(title, text, false)
	}
	return err
}

func (s *Service) offered(ctx context.Context, p pairing.Pairing, m Message) error {
	f := Folder{ID: m.ShareID, PairingID: p.ID, Direction: In, Name: m.Name, Write: m.Write, Gateway: m.Gateway, Minutes: m.Minutes, State: StatePendingIn}
	if err := f.validate(); err != nil {
		return refusal{http.StatusBadRequest, err.Error()}
	}
	if existing, err := load(ctx, s.db, f.ID); err == nil {
		if existing.PairingID == p.ID && existing.Direction == In && existing.State == StatePendingIn {
			return nil // o mesmo pedido, repetido por outro canal
		}
		return refusal{http.StatusConflict, "esta partilha já não vale"}
	}
	if err := s.create(ctx, f); err != nil {
		return refusal{http.StatusConflict, err.Error()}
	}
	how := "só para ver"
	if f.Write {
		how = "para ver e alterar"
	}
	s.peers.Notify("Pasta oferecida", p.PeerName+" quer partilhar a pasta «"+f.Name+"» consigo, "+how+".", true)
	return nil
}

// PeerFolder e uma pasta deste computador como o celular a le.
type PeerFolder struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Write     bool       `json:"write"`
	Gateway   bool       `json:"gateway"`
	State     string     `json:"state"` // pending | active
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

// ForPhone diz ao celular o que este computador lhe oferece ou ja partilha com
// ele. O que acabou nao aparece: a falta dele e o aviso.
func (s *Service) ForPhone(ctx context.Context, p pairing.Pairing) ([]PeerFolder, error) {
	all, err := loadAll(ctx, s.db)
	if err != nil {
		return nil, err
	}
	list, now := []PeerFolder{}, time.Now()
	for _, f := range all {
		if f.PairingID != p.ID || f.Direction != Out {
			continue
		}
		f = f.seen(p, now)
		state := map[string]string{StatePendingOut: "pending", StateActive: "active"}[f.State]
		if state != "" {
			list = append(list, PeerFolder{f.ID, f.Name, f.Write, f.Gateway, state, f.ExpiresAt})
		}
	}
	return list, nil
}

func StatusOf(err error) int {
	var refused refusal
	switch {
	case errors.As(err, &refused):
		return refused.status
	case errors.Is(err, relay.ErrClosed):
		return http.StatusServiceUnavailable
	case errors.Is(err, relay.ErrGone):
		return http.StatusGone
	case errors.Is(err, pairing.ErrNotFound):
		return http.StatusNotFound
	}
	return http.StatusBadRequest
}
