package signin_test

import (
	"net/http"
	"strings"
	"testing"
)

func TestChangesAskWhoItIsAgain(t *testing.T) {
	p := open(t)
	session := p.enter(nil)
	secret, first := p.enableCode(session, nil)
	device := newAuthenticator(t, origin)
	for path, extra := range map[string]body{"second-step/code": nil, "second-step/passkey": nil, "second-step/recovery": nil, "second-step/remove": {"what": "all"}} {
		p.refuses(path+" so com a senha", p.post(path, session, with(extra), nil), http.StatusForbidden)
		p.refuses(path+" sem senha", p.post(path, session, body{"code": code(secret, 1)}, nil), http.StatusForbidden)
	}
	p.later()
	if done := p.register(session, device, body{"code": code(secret, 0)}); done.Code != http.StatusOK || !strings.Contains(done.Body.String(), `"recoveryCodes":[]`) {
		t.Fatalf("segundo meio: %d %s", done.Code, done.Body)
	}

	// Um desafio da entrada nao serve de prova nas definicoes, nem ao contrario.
	entrance := p.challenge()
	crossed := reply(entrance.ID, device.get(t, entrance.Options.Challenge))
	p.refuses("desafio da entrada nas definicoes", p.post("second-step/recovery", session, with(crossed), nil), http.StatusForbidden)
	var inside offer
	p.post("second-step/challenge", session, nil, &inside)
	p.refuses("desafio das definicoes na entrada", p.login(reply(inside.ID, device.get(t, inside.Options.Challenge))), http.StatusForbidden)

	p.post("second-step/challenge", session, nil, &inside)
	var renewed struct{ RecoveryCodes []string }
	p.post("second-step/recovery", session, with(reply(inside.ID, device.get(t, inside.Options.Challenge))), &renewed)
	p.refuses("codigo de recuperacao anterior", p.login(body{"code": first[0]}), http.StatusForbidden)
	p.enter(body{"code": renewed.RecoveryCodes[0]})

	off := with(body{"what": "all", "code": renewed.RecoveryCodes[1]})
	if done := p.post("second-step/remove", session, off, nil); done.Code != http.StatusOK {
		t.Fatalf("desligar: %d %s", done.Code, done.Body)
	}
	p.enter(nil)
	for _, event := range []string{"second_step_added", "recovery_codes_replaced", "second_step_removed"} {
		if !p.recorded(event) {
			t.Errorf("faltou %s na auditoria", event)
		}
	}
}

func TestPasswordGuessingInSettingsStops(t *testing.T) {
	p := open(t)
	session := p.enter(nil)
	for range 5 {
		p.refuses("senha errada", p.post("second-step/code", session, body{"password": "errada"}, nil), http.StatusForbidden)
	}
	p.refuses("senha certa durante a espera", p.post("second-step/code", session, with(nil), nil), http.StatusTooManyRequests)
	p.enter(nil) // a entrada nao fica presa por isso
}
