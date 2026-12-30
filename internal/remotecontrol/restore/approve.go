package restore

// A pessoa escreveu o PIN ou a senha: daqui sai so a prova, nunca o segredo, e nada se guarda.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"unicode/utf8"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/remotecontrol/proof"
)

// Os limites de um PIN (4) e de uma senha (128).
const minSecret, maxSecret = 4, 128

var (
	errNothing = errors.New("já não há sessão à espera deste computador")
	errRefused = errors.New("o outro computador não deixou repor a sessão")
	errOld     = errors.New("o outro Bindnet ainda não sabe repor sessões; atualize-o")
)

// Approve pede ao outro computador que confira o segredo. So com um «sim» assinado por ele o
// carimbo cresce e o agente repoe.
func (v *Visitor) Approve(ctx context.Context, id, secret string) error {
	v.mu.Lock()
	waiting := v.nodes[id] != nil && v.now().Sub(v.seen) < stale
	v.mu.Unlock()
	on, err := v.on(ctx, id)
	switch {
	case err != nil:
		return err
	case !waiting || !on:
		return errNothing
	case utf8.RuneCountInString(secret) < minSecret || utf8.RuneCountInString(secret) > maxSecret:
		return errors.New("o PIN tem pelo menos 4 algarismos e a senha até 128 caracteres")
	}
	p, err := v.find(ctx, id)
	if err != nil {
		return err
	}
	if p.Mobile {
		return errRefused
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	ask := request{Subject: hex.EncodeToString(raw), PublicAddress: v.address(ctx)}
	if ask.Proof, err = proof.Of(proof.Key(secret, p.ID), p.SharedKey, subjectPrefix+ask.Subject); err != nil {
		return err
	}
	var got reply
	err = v.peers.CallPeer(ctx, p, http.MethodPost, "/"+p.ID+"/restore", ask, &got)
	switch {
	case pairing.PeerStatus(err) == http.StatusNotFound:
		return errOld
	case err != nil:
		return err
	case got.State != stateApproved:
		return errRefused
	}
	v.mu.Lock()
	v.approve(id)
	v.mu.Unlock()
	v.wake()
	return nil
}

// approve faz crescer o carimbo do no. Chama-se com o cadeado na mao.
func (v *Visitor) approve(id string) {
	// Os milissegundos crescem mesmo depois de o backend reiniciar.
	v.stamps[id] = max(v.now().UnixMilli(), v.stamps[id]+1)
	if node := v.nodes[id]; node != nil {
		node.state = stateApproved
	}
}
