package restore

import (
	"context"
	"errors"
	"testing"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/remotecontrol/proof"
)

// fakeHost e o computador visitado sem base de dados: so abre com a prova «certa».
type fakeHost struct {
	Host
	has, locked, idle bool
	checked           []string
}

func (h *fakeHost) Secret(context.Context, string) (bool, bool, error) { return h.has, h.locked, nil }
func (h *fakeHost) Reopened(context.Context, pairing.Pairing)          {}
func (h *fakeHost) Active(context.Context, string) (bool, error)       { return !h.idle, nil }
func (h *fakeHost) Check(_ context.Context, _ pairing.Pairing, subject, proof string, _ bool) error {
	h.checked = append(h.checked, subject)
	if proof != "certa" {
		return errors.New("senha ou PIN errado")
	}
	return nil
}

const subject = "00112233445566778899aabbccddeeff"

func TestNothingIsRestoredWithoutTheSecret(t *testing.T) {
	ask := request{Subject: subject, Proof: "certa"}
	for name, c := range map[string]struct {
		host   fakeHost
		near   bool
		mobile bool
		ask    request
	}{
		"sem PIN nem senha definidos": {host: fakeHost{}, near: true, ask: ask},
		"prova errada":                {host: fakeHost{has: true}, near: true, ask: request{Subject: subject, Proof: "outra"}},
		"de longe":                    {host: fakeHost{has: true}, near: false, ask: ask},
		"sem sessao ativa":            {host: fakeHost{has: true, idle: true}, near: true, ask: ask},
		"um celular":                  {host: fakeHost{has: true}, near: true, mobile: true, ask: ask},
		"assunto inventado":           {host: fakeHost{has: true}, near: true, ask: request{Subject: "x", Proof: "certa"}},
		"sem prova":                   {host: fakeHost{has: true}, near: true, ask: request{}},
	} {
		host := c.host
		// Sem senha definida, a verificacao verdadeira recusa; o falso faz o mesmo.
		if name == "sem PIN nem senha definidos" {
			c.ask.Proof = "outra"
		}
		got, err := answer(context.Background(), &host, pairing.Pairing{Mobile: c.mobile}, c.near, c.near, c.ask)
		if got.State == stateApproved {
			t.Errorf("%s: aprovou (%v)", name, err)
		}
		if !c.near && len(host.checked) > 0 {
			t.Errorf("%s: de longe o segredo nem se experimenta", name)
		}
	}
	host := &fakeHost{has: true}
	got, err := answer(context.Background(), host, pairing.Pairing{}, true, true, ask)
	if err != nil || got.State != stateApproved || len(host.checked) != 1 || host.checked[0] != "restore:"+subject {
		t.Fatalf("com a prova certa: %+v %v %v", got, err, host.checked)
	}
}

func TestWithoutProofItOnlySaysWhatIsMissing(t *testing.T) {
	for want, c := range map[string]struct {
		host fakeHost
		near bool
	}{
		stateFar:      {host: fakeHost{has: true}},
		stateNoSecret: {near: true},
		stateLocked:   {host: fakeHost{has: true, locked: true}, near: true},
		stateReady:    {host: fakeHost{has: true}, near: true},
	} {
		host := c.host
		got, err := answer(context.Background(), &host, pairing.Pairing{}, c.near, c.near, request{})
		if err != nil || got.State != want || len(host.checked) > 0 {
			t.Errorf("%s: %+v %v", want, got, err)
		}
	}
}

func TestTheSamePublicAddressCountsAsTheSameNetwork(t *testing.T) {
	const home, other = "203.0.113.7", "198.51.100.9"
	for _, c := range []struct {
		observed, claimed, own string
		same                   bool
	}{
		{observed: home, own: home, same: true},
		{claimed: home, own: home, same: true},
		{observed: "::ffff:" + home, own: home, same: true},
		// O que a ligacao mostra vale mais do que o que o outro diz de si.
		{observed: other, claimed: home, own: home},
		{claimed: other, own: home},
		{claimed: home},
		{own: home},
		{claimed: "192.168.1.2", own: "192.168.1.2"},
		{claimed: "nada", own: "nada"},
	} {
		if got := SamePublic(c.observed, c.claimed, c.own); got != c.same {
			t.Errorf("SamePublic(%q, %q, %q) = %v", c.observed, c.claimed, c.own, got)
		}
	}
}

// keyed confere a prova como o checkPassword: a chave guardada do PIN e o assunto do pedido.
type keyed struct{ *fakeHost }

func (keyed) Check(_ context.Context, p pairing.Pairing, subject, sent string, _ bool) error {
	want, err := proof.Of(proof.Key("4821", p.ID), p.SharedKey, subject)
	if err != nil || want != sent {
		return errors.New("senha ou PIN errado")
	}
	return nil
}

// visited e o outro computador a responder a serio a quem pede.
type visited struct{ fakePeer }

func (v *visited) CallPeer(ctx context.Context, p pairing.Pairing, _, _ string, body, out any) error {
	// Sem prova faz-se de longe: senao a sondagem repunha antes de se escrever o PIN.
	proven := body.(request).Proof != ""
	got, err := answer(ctx, keyed{&fakeHost{has: true}}, p, proven, proven, body.(request))
	*out.(*reply) = got
	return err
}

func TestTheProofSentIsTheOneTheOtherSideChecks(t *testing.T) {
	v := visitor(&fakePeer{})
	v.peers = &visited{}
	waiting(v, true)
	if v.Approve(context.Background(), "n", "1111") == nil || v.Stamp("n") != 0 {
		t.Fatal("PIN errado")
	}
	if err := v.Approve(context.Background(), "n", "4821"); err != nil || v.Stamp("n") == 0 {
		t.Fatalf("PIN certo: %v", err)
	}
}
