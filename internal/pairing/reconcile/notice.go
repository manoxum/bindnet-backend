package reconcile

import (
	"context"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/store"
	"bindnet/backend/internal/trace"
)

// retryNotice repete o aviso de fim que nao chegou ao outro lado.
func (s *Reconciler) retryNotice(ctx context.Context, p model.Pairing, channels []string) bool {
	suffix := map[string]string{model.StateDeclinedLocal: "/decline", model.StateCancelledLocal: "/cancel", model.StateRevokedLocal: "/revoke"}[p.State]
	if suffix == "" {
		return false
	}
	err := s.CallPeer(ctx, p, "POST", "/"+p.ID+suffix, nil, nil)
	if err != nil && !protocol.PeerGone(err) {
		_ = store.SetState(ctx, s.DB, p.ID, p.State, model.NoticePending+err.Error())
		return false
	}
	_ = store.SetState(ctx, s.DB, p.ID, p.State, "")
	return false
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

// diffServices devolve o que entrou e o que saiu entre duas listas.
func diffServices(before, after []string) (added, removed []string) {
	had := map[string]bool{}
	for _, name := range before {
		had[name] = true
	}
	now := map[string]bool{}
	for _, name := range after {
		now[name] = true
		if !had[name] {
			added = append(added, name)
		}
	}
	for _, name := range before {
		if !now[name] {
			removed = append(removed, name)
		}
	}
	return added, removed
}

// heard leva ao rasto o que o outro lado mudou no acordo.
func heard(p model.Pairing, action string, details map[string]any) {
	trace.Report(trace.Event{Channel: "pairing", Action: action, Direction: trace.In, Result: "ok", PairingID: p.ID,
		Object: p.PeerName, DeviceName: p.PeerName, Details: details})
}

// reach regista quando o outro no deixa de responder e quando volta.
func (s *Reconciler) reach(p model.Pairing, back bool) {
	action := "peer_lost"
	if back {
		action = "peer_back"
	}
	heard(p, action, nil)
}
