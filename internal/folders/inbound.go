package folders

import (
	"context"
	"errors"
	"net/http"
	"time"

	"bindnet/backend/internal/folders/relay"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/permissions"
)

// refusal e uma recusa, com o estado HTTP.
type refusal struct {
	status int
	reason string
}

func (r refusal) Error() string { return r.reason }

// Receive trata uma mensagem ja autenticada do outro no. Uma partilha so responde
// ao no com quem foi feita.
func (s *Service) Receive(ctx context.Context, p pairing.Pairing, m Message) error {
	gone := refusal{http.StatusGone, "esta partilha já não existe"}
	if !idPattern.MatchString(m.ShareID) {
		return refusal{http.StatusBadRequest, "partilha inválida"}
	}
	if m.Action == "offer" {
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
		case "terms":
			return f.changed(m) // nao mexe no estado nem nos avisos por entregar
		default:
			return refusal{http.StatusBadRequest, "ação desconhecida"}
		}
		return nil
	})
	if errors.Is(err, pairing.ErrNotFound) {
		return gone
	}
	if err == nil && m.Action == "terms" {
		s.relay.Cut(m.ShareID)
	}
	if err == nil && title != "" {
		s.peers.Notify(title, text, false)
	}
	return err
}

func (s *Service) offered(ctx context.Context, p pairing.Pairing, m Message) error {
	f := Folder{ID: m.ShareID, PairingID: p.ID, Direction: In, Name: m.Name, Write: m.Write, Gateway: m.Gateway, Removable: m.Removable, Minutes: m.Minutes, State: StatePendingIn}
	if err := f.validate(); err != nil {
		return refusal{http.StatusBadRequest, err.Error()}
	}
	// Quem envia e que diz se e uma unidade: dize-lo nao abre o que esta fechado as pastas.
	allowed := func(key string) bool { return permissions.Allowed(ctx, s.db, p.ID, p.Mobile, key) }
	if !allowed(permissions.FoldersOffer) || f.Removable && !allowed(permissions.DrivesMount) {
		return refusal{http.StatusForbidden, "este nó não aceita pastas ou unidades suas: o dono desligou-o nas permissões"}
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
	if f.Removable {
		return nil // o programa monta-a sozinho: nao ha nada a perguntar
	}
	s.peers.Notify("Pasta oferecida", p.PeerName+" quer partilhar a pasta «"+f.Name+"» consigo, "+how+".", true)
	return nil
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
