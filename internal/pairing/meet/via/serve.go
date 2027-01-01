package via

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/protocol"
)

// recheck: em quanto tempo acaba uma ligacao que deixou de ser aceite.
const recheck = 5 * time.Second

// RegisterPeerRoutes regista a pergunta, que so um no emparelhado pode fazer.
func (v *Via) RegisterPeerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/mesh/pairing/{id}"+path, v.asked)
}

func (v *Via) asked(w http.ResponseWriter, r *http.Request) {
	p, err := v.SignedLive(r, r.PathValue("id"), nil)
	switch {
	case err != nil:
		v.RefuseEnded(w, r, r.PathValue("id"), http.StatusUnauthorized)
		http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
		return
	case p.Mobile || !strings.EqualFold(r.Header.Get("Upgrade"), upgrade):
		http.Error(w, "pedido inválido", http.StatusBadRequest)
		return
	case protocol.RequestSource(r) == "": // a vista do servidor do gateway, nunca
		http.Error(w, "só por dentro do TLS deste Bindnet", http.StatusForbidden)
		return
	case !v.On(r.Context()):
		http.Error(w, "este Bindnet não ajuda a encontrar outros", http.StatusForbidden)
		return
	case !v.allow(p.ID):
		http.Error(w, "demasiadas perguntas", http.StatusTooManyRequests)
		return
	}
	stream, err := agentlink.SwitchTo(w, upgrade)
	if err != nil {
		return
	}
	v.answer(p.ID, stream)
}

func (v *Via) answer(from string, stream io.ReadWriteCloser) {
	var question ask
	if hear(stream, lineWait, &question) != nil || question.clean() != nil || !v.fresh(question.Nonce) {
		_ = say(stream, answer{})
		stream.Close()
		return
	}
	ctx := context.Background()
	me, err := v.Identity(ctx)
	if err == nil && bindnetid.Of(me.Fingerprint) == question.Want {
		own, _ := v.Own(ctx)
		if say(stream, answer{Found: true, At: own}) != nil {
			stream.Close()
			return
		}
		trace("outro Bindnet chegou a este pela malha")
		v.Called(stream, question.At)
		return
	}
	defer stream.Close()
	if err != nil || !v.take(from) {
		_ = say(stream, answer{})
		return
	}
	defer v.give(from)
	wait := askWait - time.Duration(maxHops-question.Hops+1)*lessEach
	next, to, err := v.reach(ctx, question, from, wait)
	if err != nil {
		_ = say(stream, answer{})
		return
	}
	defer next.stream.Close()
	if say(stream, answer{Found: true, At: next.at}) == nil {
		trace("a levar uma ligação entre dois Bindnets")
		v.carry(stream, next.stream, from, to)
		trace("a ligação entre os dois Bindnets acabou")
	}
}

// carry copia nos dois sentidos ate um lado fechar, um dos dois emparelhamentos acabar ou o
// dono desligar a opcao.
func (v *Via) carry(a, b io.ReadWriteCloser, pairings ...string) {
	done := make(chan struct{}, 2)
	for _, pair := range [][2]io.ReadWriteCloser{{a, b}, {b, a}} {
		go func() { _, _ = io.Copy(pair[0], pair[1]); done <- struct{}{} }()
	}
	for {
		select {
		case <-done:
			return
		case <-time.After(recheck):
			valid := v.On(context.Background())
			for _, id := range pairings {
				_, err := v.LiveByID(context.Background(), id)
				valid = valid && err == nil
			}
			if !valid {
				return
			}
		}
	}
}
