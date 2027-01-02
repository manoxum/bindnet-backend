package remotecontrol

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/permissions"
	"bindnet/backend/internal/remotecontrol/users"
)

// receive trata uma mensagem ja autenticada do outro no.
func (s *Service) receive(ctx context.Context, p pairing.Pairing, m message) (accepted, error) {
	given := accepted{}
	if !grantPattern.MatchString(m.GrantID) {
		return given, refusal{http.StatusBadRequest, "pedido de controle inválido"}
	}
	terms := s.kind.adjust(m.Terms.reversed())
	if m.Action != "end" && terms.validate() != nil {
		return given, refusal{http.StatusBadRequest, "termos do controle inválidos"}
	}
	if m.Action == "request" && m.OldProof != "" && m.Proof == "" {
		return given, refusal{http.StatusUpgradeRequired, "atualize este Bindnet (ou app) para entrar com a senha, ou peça sem senha"}
	}
	if m.Action == "request" && !permissions.Allowed(ctx, s.db, p.ID, p.Mobile, map[bool]string{false: permissions.ControlRequest, true: permissions.DisplayRequest}[s.kind == Display]) {
		return given, refusal{http.StatusForbidden, "este nó não aceita pedidos destes seus: o dono desligou-os nas permissões"}
	}
	unlocked, byPIN, who := m.Action == "request" && m.Proof != "", false, users.User{}
	if unlocked {
		if s.kind == Control && terms.Mode == ModeSend {
			return given, refusal{http.StatusBadRequest, "a senha só dá acesso para controlar este computador"}
		}
		found, pin, err := s.checkPassword(ctx, p, m)
		if err != nil {
			return given, err
		}
		who, byPIN = found, pin
		if terms, err = s.kind.given(terms, who.Rights); err != nil {
			return given, err
		}
	}
	stale := refusal{http.StatusConflict, "este pedido de controle já não vale"}
	title, text, before := "", "", s.offered(p.ID, m.GrantID)
	_, err := s.update(ctx, p.ID, func(_ pairing.Pairing, g *Grant) error {
		// O utilizador pode ter sido suspenso ou mudado (ou tudo encerrado) depois de conferido:
		// aqui ja se esta sob o mesmo trinco de quem o altera.
		if unlocked && !s.stillAllowed(ctx, who.ID, p.ID, terms) {
			return stale
		}
		if handled, took, err := s.answered(ctx, p, m, terms, g); err != nil || handled {
			if took {
				given = accepted{}
				title, text = s.kind.title("Sessão ativa: "), p.PeerName+" aceitou a alteração."
			}
			return err
		}
		switch m.Action {
		case "request":
			// Um pedido com senha repetido (ou reenviado por outro) nao reabre o que acabou.
			if unlocked && g.ID == m.GrantID {
				if g.State != StateActive {
					return stale
				}
				given = accepted{Accepted: true, Near: g.Near, Terms: g.Terms}
				return nil
			}
			// Sem senha tambem nao: a chave do canal sai deste identificador, e com ele voltava o que
			// o agente guarda so para um acordo.
			if g.ID == m.GrantID && g.over(p, time.Now()) {
				return stale
			}
			// Alterar um acordo que os dois tem: fica a espera, e o que vigora continua.
			if !unlocked && !p.Mobile && m.Replaces != "" && g.ID == m.Replaces && newNode(p, *g, time.Now()).State == StateActive {
				given.Kept = true
				title, text = s.kind.title("Alteração pedida: "), p.PeerName+" "+s.kind.wish(terms.Mode)+"."
				asked := &Proposal{GrantID: m.GrantID, Terms: terms, At: time.Now()}
				return s.keep(ctx, p.ID, func(all *proposals) { all.Received = asked })
			}
			if p.Mobile && !unlocked {
				before := *g
				if handled, changed := g.cross(m.GrantID, terms); handled {
					if changed && m.Paired {
						*g = before // aqui so se quis o outro sentido: e isso que fica pedido
						return nil
					}
					if changed {
						title, text = s.kind.title("Pedido de "), p.PeerName+" também "+s.kind.wish(terms.Mode)+"."
					}
					return nil
				}
			}
			// Os dois quiseram o mesmo: esta de acordo, nao se volta a perguntar.
			// Ao emparelhar pelo celular ja se viu tudo o que ele dava; aqui, pedir mais do que isto pergunta-se.
			more := p.Mobile && !m.Paired && terms.Mode == ModeBoth && g.Mode != ModeBoth
			if common, agreed := g.meet(terms); agreed && !unlocked && !more {
				g.ID = m.GrantID
				g.activate(common, "right", time.Now())
				given = accepted{Accepted: true, Near: g.Near, Terms: g.Terms}
				title, text = s.kind.title("Sessão ativa: "), p.PeerName+" confirmou."
				return nil
			}
			// Um celular le daqui o acordo que ja tem; trocar a chave cortava a sessao.
			if p.Mobile && !unlocked && g.State == StateActive && !g.Near && terms.within(g.Terms) {
				given = accepted{Accepted: true, Near: g.Near, Terms: g.Terms}
				return nil
			}
			if m.Paired && !unlocked {
				return nil // nao foi aceite ao emparelhar: so um pedido feito de proposito se mostra
			}
			// Quem pede de novo ja nao tem o acordo anterior: substitui-o. A senha entra sempre.
			if !unlocked && !more && g.State == StatePendingOut && g.ID != m.GrantID {
				return refusal{http.StatusConflict, "há um pedido de controle no sentido contrário por responder"}
			}
			g.ID, g.State, g.Terms, g.ExpiresAt, g.Notice, g.Enabled, g.Near = m.GrantID, StatePendingIn, terms, nil, false, false, false
			title, text = s.kind.title("Pedido de "), p.PeerName+" "+s.kind.wish(terms.Mode)+"."
			if unlocked {
				g.activate(terms, "left", time.Now())
				g.Near = byPIN
				if err := s.openedBy(ctx, who, p.ID, g); err != nil {
					return err
				}
				given = accepted{Accepted: true, Near: g.Near, Terms: g.Terms}
				title, text = s.kind.title(map[bool]string{false: "Entrou com senha: ", true: "Entrou com PIN: "}[byPIN]), "«"+who.Name+"», a partir de "+p.PeerName+", não precisou de confirmação."
			}
		case "accept":
			if g.State == StateActive && g.ID == m.GrantID {
				return nil // resposta repetida
			}
			if g.State != StatePendingOut || g.ID != m.GrantID || !terms.within(g.Terms) {
				return stale
			}
			g.activate(terms, "right", time.Now())
			g.Near = m.Near
			title, text = s.kind.title("Sessão ativa: "), p.PeerName+" aceitou o pedido."
		case "narrow":
			if g.State != StateActive || g.ID != m.GrantID || !terms.within(g.Terms) {
				return stale
			}
			if terms == g.Terms {
				return nil // aviso repetido
			}
			g.narrow(terms, time.Now())
			title, text = s.kind.title("Acordo reduzido: "), p.PeerName+" retirou parte do acesso."
		case "end":
			if g.ID != m.GrantID {
				return stale
			}
			if why, turned := refusals[m.Reason]; turned && g.State == StatePendingOut {
				title, text = s.kind.title("Não entrou: "), p.PeerName+why
				log.Printf("%s: o PIN ou a senha nao abriu em %q (%s)", s.kind.label, p.PeerName, m.Reason)
				g.turnedAway(before, time.Now())
				return nil
			}
			if g.State == StatePendingOut {
				title, text = s.kind.title("Recusado: "), p.PeerName+" recusou o pedido."
				g.State = StateDeclined
			} else if g.State == StatePendingIn || g.State == StateCrossed || g.State == StateActive {
				title, text = s.kind.title("Encerrado: "), p.PeerName+" encerrou a sessão."
				g.State = StateEnded
			}
			g.Enabled, g.Notice = false, false
		default:
			return refusal{http.StatusBadRequest, "ação de controle desconhecida"}
		}
		return nil
	})
	if err == nil && title != "" {
		s.peers.Notify(title, text, m.Action == "request")
	}
	return given, err
}

// over: o acordo com um computador ja acabou ou foi recusado. Um celular pode voltar a dizer o que tinha.
func (g Grant) over(p pairing.Pairing, now time.Time) bool {
	state := newNode(p, g, now).State
	return !p.Mobile && (state == StateEnded || state == StateDeclined)
}

// meet junta dois pedidos cruzados no mesmo sentido: fica o mais estreito de
// cada termo, que e o que os dois lados quiseram.
func (g Grant) meet(terms Terms) (Terms, bool) {
	if g.State != StatePendingOut && g.State != StatePlanned {
		return Terms{}, false
	}
	common := Terms{Mode: g.Mode, Minutes: terms.Minutes, Screen: g.Screen && terms.Screen}
	if g.Mode == ModeBoth {
		common.Mode = terms.Mode
	}
	if !common.within(g.Terms) {
		common.Minutes = g.Minutes
	}
	return common, common.within(g.Terms) && common.within(terms)
}

func statusOf(err error) int {
	var refused refusal
	switch {
	case errors.As(err, &refused):
		return refused.status
	case errors.Is(err, pairing.ErrNotFound):
		return http.StatusNotFound
	}
	return http.StatusBadRequest
}
