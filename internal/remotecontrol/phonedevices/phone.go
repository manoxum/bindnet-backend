package phonedevices

// O que o celular diz e pergunta. Nao recebe ligacoes: ve o pedido quando pergunta.

import (
	"context"
	"errors"
	"time"

	"bindnet/backend/internal/pairing"
)

// message e o que o celular envia, assinado: a decisao da pessoa.
type message struct {
	Action  string `json:"action"` // allow | deny | end
	Device  string `json:"device"`
	GrantID string `json:"grantId"`
	Minutes int    `json:"minutes"`
}

// phoneDevice e uma autorizacao vista do celular.
type phoneDevice struct {
	State        string `json:"state"`
	GrantID      string `json:"grantId"`
	Minutes      int    `json:"minutes"`
	ExpiresAt    int64  `json:"expiresAt"` // segundos; 0 = sem prazo
	Asked        bool   `json:"asked"`
	AskedMinutes int    `json:"askedMinutes"`
	Wish         Wish   `json:"wish"`
	// AskID e Proof: o pedido traz a prova da senha do celular.
	AskID string `json:"askId,omitempty"`
	Proof string `json:"passwordProof,omitempty"`
}

type phoneView struct {
	Camera     phoneDevice `json:"camera"`
	Microphone phoneDevice `json:"microphone"`
}

func (s *Service) phoneView(ctx context.Context, id string) (phoneView, error) {
	read := func(device string) (phoneDevice, error) {
		at := slot{id, device}
		g, err := load(ctx, s.db, at)
		g = g.at(time.Now())
		s.mu.Lock()
		defer s.mu.Unlock()
		found := phoneDevice{State: g.State, GrantID: g.ID, Minutes: g.Minutes, Asked: g.Asked, AskedMinutes: g.AskedMinutes, ExpiresAt: g.until(), Wish: s.turns[at].wish}
		if g.Asked {
			found.AskID, found.Proof = s.turns[at].ask, s.turns[at].proof
		}
		return found, err
	}
	camera, cameraErr := read(Camera)
	microphone, err := read(Microphone)
	return phoneView{camera, microphone}, errors.Join(cameraErr, err)
}

// receive trata uma decisao ja autenticada do celular p.
func (s *Service) receive(ctx context.Context, p pairing.Pairing, m message) error {
	switch {
	case !known(m.Device):
		return errDevice
	case m.Action != "deny" && !grantPattern.MatchString(m.GrantID):
		return errGrant
	case m.Action == "allow" && validMinutes(m.Minutes) != nil:
		return errMinutes
	}
	title := ""
	_, err := s.update(ctx, slot{p.ID, m.Device}, func(g *Grant, now time.Time) error {
		switch m.Action {
		case "allow":
			if g.ID == m.GrantID {
				// Repetida: confirma o que vale, mas nunca reabre o que acabou.
				if g.at(now).State != StateActive {
					return errGrant
				}
				return nil
			}
			g.allow(m.GrantID, m.Minutes, now)
			title = p.PeerName + " autorizou " + label(m.Device)
		case "deny":
			if g.AskedAt == nil {
				return nil
			}
			// Dizer que nao desta vez nao retira uma autorizacao que ja havia.
			if g.AskedAt = nil; g.at(now).State != StateActive {
				g.State = StateDenied
			}
			title = p.PeerName + " não autorizou " + label(m.Device)
		case "end":
			if g.ID != m.GrantID {
				return errGrant
			}
			if g.State == StateActive {
				g.end()
			}
		default:
			return errors.New("ação desconhecida")
		}
		return nil
	})
	if err == nil && title != "" {
		s.peers.Notify("📷 "+title, "Veja em Placas do celular.", false)
	}
	return err
}

func label(device string) string {
	if device == Camera {
		return "a câmara neste computador"
	}
	return "o microfone neste computador"
}
