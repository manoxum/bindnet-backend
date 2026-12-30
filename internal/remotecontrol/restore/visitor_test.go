package restore

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/protocol"
)

// fakePeer e o outro computador: responde com state, ou com o erro.
type fakePeer struct {
	state  string
	err    error
	asked  []request
	notify int
}

func (p *fakePeer) CallPeer(_ context.Context, _ pairing.Pairing, _, _ string, body, out any) error {
	p.asked = append(p.asked, body.(request))
	if p.err != nil {
		return p.err
	}
	state := p.state
	if state == stateApproved && body.(request).Proof == "" {
		state = stateReady
	}
	out.(*reply).State = state
	return nil
}

func (p *fakePeer) Notify(string, string, bool) { p.notify++ }

func visitor(peer *fakePeer) *Visitor {
	v := NewVisitor(peer, func(context.Context, string) (pairing.Pairing, error) {
		return pairing.Pairing{ID: "n", PeerName: "Casa", SharedKey: "0707070707070707070707070707070707070707070707070707070707070707"}, nil
	}, func(context.Context, string) (bool, error) { return true, nil }, func(context.Context) string { return "" }, func() {})
	v.spawn = func(work func()) { work() }
	return v
}

func waiting(v *Visitor, on bool) {
	status, _ := json.Marshal(map[string]any{"nodes": map[string]any{"n": map[string]any{"awaitingPin": on}}})
	v.Observe(status)
}

func TestNearComesBackWithoutPin(t *testing.T) {
	for _, state := range []string{stateReady, stateNoSecret} {
		peer := &fakePeer{state: state}
		v := visitor(peer)
		waiting(v, true)
		waiting(v, true)
		if v.Stamp("n") == 0 || len(v.Prompts()) != 0 || peer.notify != 1 || len(peer.asked) != 2 || peer.asked[0].Proof != "" || peer.asked[0].Restored || !peer.asked[1].Restored {
			t.Fatalf("%s: perto repoe uma vez, sem PIN: %d %+v %d", state, v.Stamp("n"), v.Prompts(), peer.notify)
		}
	}
}

func TestFarLockedOrOldStaysClosed(t *testing.T) {
	for _, peer := range []*fakePeer{{state: stateFar}, {state: stateLocked}, {err: &protocol.PeerError{Status: http.StatusNotFound}}} {
		v := visitor(peer)
		waiting(v, true)
		if v.Stamp("n") != 0 || peer.notify != 0 {
			t.Fatalf("%q %v: nao se repoe", peer.state, peer.err)
		}
	}
}

func TestTheQuestionIsRepeatedWhileWaiting(t *testing.T) {
	peer := &fakePeer{state: stateFar}
	v := visitor(peer)
	now := time.Now()
	v.now = func() time.Time { return now }
	waiting(v, true)
	peer.state = stateReady
	waiting(v, true)
	if len(peer.asked) != 1 || v.Stamp("n") != 0 {
		t.Fatal("de longe nao se repoe, nem se pergunta a cada estado")
	}
	now = now.Add(time.Minute)
	waiting(v, true)
	if v.Stamp("n") == 0 {
		t.Fatal("chegado perto, repoe")
	}
}
