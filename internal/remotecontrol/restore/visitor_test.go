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
	}, func(context.Context) (bool, error) { return true, nil }, func(context.Context) string { return "" }, func() {})
	v.spawn = func(work func()) { work() }
	return v
}

func waiting(v *Visitor, on bool) {
	status, _ := json.Marshal(map[string]any{"nodes": map[string]any{"n": map[string]any{"awaitingPin": on}}})
	v.Observe(status)
}

func TestNoPinNoRestore(t *testing.T) {
	peer := &fakePeer{state: stateApproved}
	v := visitor(peer)
	if v.Approve(context.Background(), "n", "1234") == nil || len(peer.asked) > 0 {
		t.Fatal("sem nada a espera nao se pergunta ao outro")
	}
	waiting(v, true)
	waiting(v, true)
	if v.Stamp("n") != 0 || len(v.Prompts()) != 1 || peer.notify != 1 {
		t.Fatalf("so se pede o PIN, uma vez: %d %+v %d", v.Stamp("n"), v.Prompts(), peer.notify)
	}
	peer.state = stateFar
	if v.Approve(context.Background(), "n", "1234") == nil || v.Stamp("n") != 0 {
		t.Fatal("recusado pelo outro, nao se repoe")
	}
	peer.state, peer.err = stateApproved, &protocol.PeerError{Status: http.StatusForbidden}
	if v.Approve(context.Background(), "n", "1234") == nil || v.Stamp("n") != 0 {
		t.Fatal("PIN errado nao repoe")
	}
	peer.err = nil
	if err := v.Approve(context.Background(), "n", "1234"); err != nil || v.Stamp("n") == 0 || len(v.Prompts()) != 0 {
		t.Fatalf("aprovado: %v %d %+v", err, v.Stamp("n"), v.Prompts())
	}
	for _, sent := range peer.asked {
		if sent.Proof == "1234" || sent.Subject == "1234" {
			t.Fatal("o PIN nunca vai na rede")
		}
	}
}

func TestCancelledOrUnsupportedStaysClosed(t *testing.T) {
	peer := &fakePeer{state: stateApproved}
	v := visitor(peer)
	waiting(v, true)
	v.Dismiss("n")
	if len(v.Prompts()) != 0 || v.Stamp("n") != 0 {
		t.Fatal("cancelado")
	}
	// Na ligacao seguinte volta a perguntar.
	waiting(v, false)
	waiting(v, true)
	if len(v.Prompts()) != 1 {
		t.Fatal("volta a pedir depois de voltar a ligar")
	}
	// Um Bindnet antigo nao conhece a rota: nao se pede nada nem se repoe.
	waiting(v, false)
	peer.err = &protocol.PeerError{Status: http.StatusNotFound}
	waiting(v, true)
	if len(v.Prompts()) != 0 || v.Stamp("n") != 0 {
		t.Fatalf("antigo: %+v", v.Prompts())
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
	if len(peer.asked) != 1 || len(v.Prompts()) != 0 {
		t.Fatal("de longe nao se mostra, nem se pergunta a cada estado")
	}
	now = now.Add(time.Minute)
	waiting(v, true)
	if len(v.Prompts()) != 1 {
		t.Fatal("chegado perto, pede o PIN")
	}
	// Fechado o programa, ja nao se pede nem se aprova.
	now = now.Add(time.Minute)
	if len(v.Prompts()) != 0 || v.Approve(context.Background(), "n", "1234") == nil {
		t.Fatal("sem o agente nao ha o que repor")
	}
}
