package reconcile

import (
	"context"
	"errors"
	"slices"

	"bindnet/backend/internal/pairing/agree"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/store"
)

// pendingEnd traduz o estado do outro lado num fim local.
var pendingEnd = map[string]map[string]string{
	model.StatePendingOut: {model.StateDeclinedLocal: model.StateDeclinedRemote, model.StateCancelledRemote: model.StateCancelledLocal},
	model.StatePendingIn:  {model.StateCancelledLocal: model.StateCancelledRemote, model.StateDeclinedRemote: model.StateDeclinedLocal},
}

// syncPending ve se o outro lado ja decidiu. Ainda nao ha chave, por isso nada vem
// assinado: o pior que alguem no meio consegue e fazer desistir de um pedido.
func (s *Reconciler) syncPending(ctx context.Context, p model.Pairing, channels []string) bool {
	var remote protocol.StatusMessage
	err := protocol.CallPeer(ctx, channels, s.PanelPort, "GET", "/"+p.ID+"/status", nil, p, &remote)
	if protocol.PeerGone(err) && !s.peerIsExpected(ctx, p, channels) {
		err = errors.New("os canais guardados respondem por outro servidor: o pedido mantém-se até o reencontrar")
	}
	if protocol.PeerGone(err) {
		next := model.StateDeclinedRemote
		if p.State == model.StatePendingIn {
			next = model.StateCancelledRemote
		}
		return s.end(ctx, p, next, "o outro Bindnet já não reconhece este pedido")
	}
	if err == nil && remote.Fingerprint != "" && remote.Fingerprint != p.PeerFingerprint {
		err = errors.New("o canal respondeu com outro servidor (fingerprint diferente)")
	}
	store.TouchContact(ctx, s.DB, p.ID, err)
	s.Reach.Set(p.ID, err != nil)
	if next, ended := pendingEnd[p.State][remote.State]; err == nil && ended {
		return s.end(ctx, p, next, "")
	}
	return false
}

// syncConfirming recupera um aviso perdido: o estado, assinado, diz se a pessoa do
// outro lado ja confirmou ou desistiu.
func (s *Reconciler) syncConfirming(ctx context.Context, p model.Pairing, channels []string) bool {
	var remote protocol.StatusMessage
	err := protocol.CallPeer(ctx, channels, s.PanelPort, "GET", "/"+p.ID+"/status", nil, p, &remote)
	if err != nil || remote.Fingerprint != p.PeerFingerprint {
		return false // ate ao prazo, volta-se a tentar
	}
	if slices.Contains([]string{model.StateCancelledLocal, model.StateCancelledRemote, model.StateRevokedLocal, model.StateRevokedRemote}, remote.State) {
		return s.end(ctx, p, model.StateCancelledRemote, "")
	}
	if remote.Confirmed || remote.State == model.StateActive {
		_, _ = agree.Confirm(ctx, s.Node, p.ID, false) // avisa ela propria quem tem de saber
	}
	return false
}

// expireConfirm desiste de um codigo que ninguem confirmou a tempo.
func (s *Reconciler) expireConfirm(ctx context.Context, p model.Pairing, channels []string) bool {
	reason := "o código não foi confirmado a tempo nos dois lados"
	if len(channels) > 0 { // o outro lado pode ja estar ativo: avisa-se
		reason = model.NoticePending + reason
	}
	return s.end(ctx, p, model.StateCancelledLocal, reason)
}

// end termina um pedido se entretanto ninguem o fez avancar.
func (s *Reconciler) end(ctx context.Context, p model.Pairing, state, reason string) bool {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	current, err := store.Get(ctx, s.DB, p.ID)
	if err != nil || current.State != p.State {
		return false
	}
	_ = store.SetState(ctx, s.DB, p.ID, state, reason)
	s.Emit("🔌 Emparelhamento terminado", p.PeerName+": o pedido de emparelhamento não foi concluído.", true)
	return true
}
