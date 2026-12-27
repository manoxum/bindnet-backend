// Package agree conduz o que vai da aceitacao ao emparelhamento ativo: mostrar o
// numero de quem pediu, fazer o codigo e esperar que as duas pessoas digam que e
// o mesmo. O calculo esta em signing; aqui esta quem avanca, e quando.
package agree

import (
	"context"
	"errors"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"
)

// ErrCommitment: quem pediu mostrou um numero que nao e o do compromisso. Alguem
// mexeu no pedido pelo caminho.
var ErrCommitment = errors.New("o pedido foi alterado pelo caminho; não continue nesta rede e volte a pedir noutra")

// Parties junta os dois lados pela ordem do protocolo. peerNonce e o numero do
// outro, acabado de chegar.
func Parties(p model.Pairing, me protocol.Identity, peerNonce string) (issuer, receiver signing.Party) {
	mine := signing.Party{PublicKey: p.PublicKey, Fingerprint: me.Fingerprint, CA: me.CA, Nonce: p.Handshake.Nonce}
	theirs := signing.Party{PublicKey: p.PeerPublicKey, Fingerprint: p.PeerFingerprint, CA: p.PeerCA, Nonce: peerNonce}
	if p.Role == model.RoleIssuer {
		return mine, theirs
	}
	return theirs, mine
}

// Revealed confere o numero de quem pediu e faz o codigo (lado de quem aceitou).
func Revealed(p *model.Pairing, me protocol.Identity, nonce string) error {
	issuer, receiver := Parties(*p, me, nonce)
	if !signing.Opens(p.Handshake.Commitment, p.ID, issuer) {
		return ErrCommitment
	}
	p.Handshake.Code = signing.Code(p.ID, issuer, receiver)
	return nil
}

// Confirm regista que a pessoa deste lado (here) ou a do outro disse que o codigo
// e o mesmo. So com as duas o emparelhamento passa a valer.
func Confirm(ctx context.Context, n *node.Node, id string, here bool) (model.Pairing, error) {
	n.Mu.Lock()
	defer n.Mu.Unlock()
	p, err := store.Get(ctx, n.DB, id)
	if err != nil || p.State == model.StateActive {
		return p, err // um aviso repetido nao muda nada
	}
	now := time.Now()
	if p.State != model.StateConfirming || p.Handshake.Code == "" || p.ConfirmExpired(now) {
		return p, model.ErrConflict
	}
	if here {
		p.Handshake.Here = true
	} else {
		p.Handshake.There, p.LastContactAt, p.LastError = true, &now, ""
	}
	done := p.Handshake.Here && p.Handshake.There
	if done {
		p.Activate()
	}
	if err := store.Save(ctx, n.DB, p); err != nil {
		return p, err
	}
	if done {
		store.DropStale(ctx, n.DB, p.PeerFingerprint, p.ID)
		n.Emit("🤝 Emparelhamento ativo", "O código foi confirmado nos dois lados com "+p.PeerName+".", true)
		n.Changed()
	}
	return p, nil
}
