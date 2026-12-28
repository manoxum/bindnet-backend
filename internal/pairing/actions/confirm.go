package actions

import (
	"context"
	"encoding/json"
	"time"

	"bindnet/backend/internal/pairing/agree"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/signing"
)

// agreeOn entrega a aceitacao e deixa p a espera do codigo, ou ja ativo quando o
// QR provou quem e o celular.
func (s *Actions) agreeOn(ctx context.Context, p *model.Pairing, me protocol.Identity, message protocol.AcceptMessage) error {
	if !p.Mobile {
		// A resposta traz o numero de quem pediu, que so agora conhece o deste no.
		var reveal protocol.RevealMessage
		if err := s.CallPeer(ctx, *p, "POST", "/"+p.ID+"/accept", message, &reveal); err != nil {
			return err
		}
		if err := agree.Revealed(p, me, reveal.Nonce); err != nil {
			return err
		}
		p.Confirming(time.Now())
		return nil
	}
	if p.Handshake.Invite != "" {
		_, mine := agree.Parties(*p, me, "")
		message.InviteProof = signing.ComputerProof(p.Handshake.Invite, p.ID, p.PeerPublicKey, mine)
	}
	// O celular nao recebe ligacoes: guarda-se a aceitacao e ele le-a.
	raw, err := json.Marshal(message)
	if err != nil {
		return err
	}
	p.MobileAccept = string(raw)
	if p.Handshake.Invite == "" {
		p.Confirming(time.Now()) // o codigo sai quando ele mostrar o numero dele
		return nil
	}
	p.Handshake.Method = model.VerifiedByInvite
	p.Activate()
	return nil
}

// Confirm: a pessoa deste lado diz que o codigo e o mesmo nos dois. O aviso ao
// outro lado e o melhor esforco: a sincronizacao le o mesmo do estado assinado.
func (s *Actions) Confirm(ctx context.Context, id string) (model.Pairing, error) {
	p, err := agree.Confirm(ctx, s.Node, id, true)
	if err != nil || p.Mobile {
		return p, err // o celular le-o no proximo status
	}
	call, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	// O outro no pode ainda so ter o anuncio por onde se lhe chegue (ver behind), que
	// acaba com o emparelhamento ativo.
	notice := p
	notice.State = model.StateConfirming
	_ = s.CallPeer(call, notice, "POST", "/"+p.ID+"/confirm", nil, nil)
	return p, nil
}
