package remotecontrol

// Uma alteracao pedida a um acordo em vigor fica a parte dele, em panel_config, ate o
// outro lado responder: o acordo continua a valer enquanto se espera.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"bindnet/backend/internal/pairing"
)

// Proposal sao os termos pedidos, do ponto de vista deste computador.
type Proposal struct {
	GrantID string `json:"grantId"`
	Terms
	At time.Time `json:"at"`
}

// proposals: a enviada por este computador e a recebida do outro.
type proposals struct {
	Sent     *Proposal `json:"sent,omitempty"`
	Received *Proposal `json:"received,omitempty"`
}

func (s *Service) proposalKey(id string) string {
	return "agreement_proposals:" + s.kind.table + ":" + id
}

func (s *Service) proposals(ctx context.Context, id string) (proposals, error) {
	var found proposals
	var text string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM panel_config WHERE key = $1`, s.proposalKey(id)).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return found, nil
	}
	if err != nil {
		return found, err
	}
	return found, json.Unmarshal([]byte(text), &found)
}

// keep muda as propostas; chama-se so dentro de update, que as protege.
func (s *Service) keep(ctx context.Context, id string, change func(*proposals)) error {
	found, err := s.proposals(ctx, id)
	if err != nil {
		return err
	}
	change(&found)
	if found.Sent == nil && found.Received == nil {
		return s.drop(ctx, id)
	}
	text, _ := json.Marshal(found)
	_, err = s.db.ExecContext(ctx, `INSERT INTO panel_config (key, value, updated_at) VALUES ($1, $2, CURRENT_TIMESTAMP)
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = CURRENT_TIMESTAMP`, s.proposalKey(id), string(text))
	return err
}

func (s *Service) drop(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM panel_config WHERE key = $1`, s.proposalKey(id))
	return err
}

// Withdraw cancela a proposta enviada (sent) ou recusa a recebida; o acordo em vigor fica.
func (s *Service) Withdraw(ctx context.Context, id string, sent bool) (Node, error) {
	var gone *Proposal
	var p pairing.Pairing
	node, err := s.update(ctx, id, func(current pairing.Pairing, g *Grant) error {
		p = current
		return s.keep(ctx, id, func(all *proposals) {
			if sent {
				gone, all.Sent = all.Sent, nil
			} else {
				gone, all.Received = all.Received, nil
			}
		})
	})
	if err == nil && gone != nil {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			// Se nao chegar, quem aceitar ouve que ja nao vale.
			_ = s.send(ctx, p, message{Action: "end", GrantID: gone.GrantID})
		}()
	}
	return node, err
}

// acceptChange aceita a proposta recebida, por inteiro ou em parte.
func (s *Service) acceptChange(ctx context.Context, e entry, asked Proposal, terms Terms) (Node, error) {
	if !terms.within(asked.Terms) {
		return Node{}, errors.New("só pode aceitar o que foi pedido, ou menos")
	}
	answer := message{Action: "accept", GrantID: asked.GrantID, Terms: terms}
	if err := s.send(ctx, e.pairing, answer); err != nil {
		if pairing.PeerStatus(err) == 409 {
			_, _ = s.Withdraw(ctx, e.pairing.ID, false)
		}
		return Node{}, err
	}
	return s.update(ctx, e.pairing.ID, func(_ pairing.Pairing, g *Grant) error {
		if g.ID != e.grant.ID || g.State != StateActive {
			return errChanged
		}
		g.ID, g.ViewOnly = asked.GrantID, false
		g.activate(terms, "left", time.Now())
		return nil
	})
}

// answered trata a resposta do outro a uma proposta, com o acordo ainda em vigor:
// aceite substitui o acordo, fim apaga so a proposta. handled diz se era uma.
func (s *Service) answered(ctx context.Context, p pairing.Pairing, m message, terms Terms, g *Grant) (handled, took bool, err error) {
	found, err := s.proposals(ctx, p.ID)
	if err != nil {
		return false, false, err
	}
	switch {
	case m.Action == "accept" && found.Sent != nil && found.Sent.GrantID == m.GrantID && g.State == StateActive:
		if !terms.within(found.Sent.Terms) {
			return false, false, nil
		}
		g.ID = m.GrantID
		g.activate(terms, "right", time.Now())
		g.Near = m.Near
		return true, true, nil
	case m.Action == "end" && found.Sent != nil && found.Sent.GrantID == m.GrantID:
		return true, false, s.keep(ctx, p.ID, func(all *proposals) { all.Sent = nil })
	case m.Action == "end" && found.Received != nil && found.Received.GrantID == m.GrantID:
		return true, false, s.keep(ctx, p.ID, func(all *proposals) { all.Received = nil })
	}
	return false, false, nil
}
