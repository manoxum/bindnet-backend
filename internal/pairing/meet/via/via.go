// Package via encontra um Bindnet atraves dos que ja estao emparelhados: A quer chegar a D,
// B conhece C e C conhece D. A pergunta passa de no em no; quem tem o ID responde, e o mesmo
// caminho fica a levar a ligacao entre os dois ate conseguirem uma direta (ver
// docs/SoT/find-by-id.md). Quem esta pelo meio so copia bytes ja cifrados: nao ganha acesso
// a nenhum dos dois, nem eles a ele.
package via

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/netip"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/store"
)

// maxAsked nos a quem se pergunta ao mesmo tempo.
const maxAsked = 8

// ErrUnknown: nenhum no da malha conhece esse ID.
var ErrUnknown = errors.New("nenhum Bindnet emparelhado conhece esse ID")

// Via pergunta e responde. Preenche-se antes de usar.
type Via struct {
	*node.Node
	// On: o dono ligou «Encontrar pelo ID». Sem isso nem se responde nem se leva nada.
	On func(context.Context) bool
	// Own e por onde a internet ve este computador; vazio se nao se sabe.
	Own func(context.Context) (netip.AddrPort, error)
	// Called recebe o fio de quem procurou este no, que passa a ser dono dele.
	Called func(stream io.ReadWriteCloser, at netip.AddrPort)

	limits
}

// Ask procura id pela malha. Devolve o fio ate ele, por onde a internet o ve, e se ha outros
// pelo meio: sem eles ja se chega la, e levar a ligacao por ai so a tornava mais lenta.
func (v *Via) Ask(ctx context.Context, id string, own netip.AddrPort) (stream io.ReadWriteCloser, at netip.AddrPort, relays bool, err error) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return nil, at, false, err
	}
	question := ask{Want: id, At: own, Hops: maxHops, Nonce: hex.EncodeToString(nonce)}
	v.fresh(question.Nonce) // se a pergunta der a volta, nao se responde a si proprio
	found, by, err := v.reach(ctx, question, "", askWait)
	if err != nil {
		return nil, at, false, err
	}
	p, err := v.LiveByID(ctx, by)
	if err != nil {
		found.stream.Close()
		return nil, at, false, err
	}
	return found.stream, found.at, bindnetid.Of(p.PeerFingerprint) != id, nil
}

type found struct {
	stream io.ReadWriteCloser
	at     netip.AddrPort
}

// reach pergunta aos nos emparelhados, menos a except: primeiro ao proprio, se for um
// deles; senao a todos, enquanto houver saltos. Diz tambem por qual emparelhamento foi.
func (v *Via) reach(ctx context.Context, question ask, except string, wait time.Duration) (found, string, error) {
	all, err := store.List(ctx, v.DB)
	if err != nil {
		return found{}, "", err
	}
	var target, others []model.Pairing
	for _, p := range all {
		switch {
		case p.ID == except || p.Mobile || p.SharedKey == "" || p.PeerCA == "" || !p.Live(time.Now()):
		case bindnetid.Of(p.PeerFingerprint) == question.Want:
			target = append(target, p)
		default:
			others = append(others, p)
		}
	}
	if len(target) > 0 {
		if got, id, err := v.first(ctx, target, question, wait); err == nil {
			return got, id, nil
		}
	}
	if question.Hops == 0 || len(others) == 0 {
		return found{}, "", ErrUnknown
	}
	question.Hops--
	return v.first(ctx, others[:min(len(others), maxAsked)], question, wait)
}

// first pergunta a todos ao mesmo tempo e fica com o primeiro que o encontrar.
func (v *Via) first(ctx context.Context, peers []model.Pairing, question ask, wait time.Duration) (found, string, error) {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	type result struct {
		found
		id string
	}
	results := make(chan result)
	for _, p := range peers {
		go func() {
			got, err := v.one(ctx, p, question, wait)
			if err != nil {
				got.stream = nil
			}
			select {
			case results <- result{got, p.ID}:
			case <-ctx.Done():
				if got.stream != nil {
					got.stream.Close()
				}
			}
		}()
	}
	for range peers {
		select {
		case r := <-results:
			if r.stream != nil {
				return r.found, r.id, nil
			}
		case <-ctx.Done():
			return found{}, "", ErrUnknown
		}
	}
	return found{}, "", ErrUnknown
}
