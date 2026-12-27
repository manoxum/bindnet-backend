package signin_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

type offer struct {
	ID      string
	Options struct {
		Challenge string
		RpID      string
	}
}

func (p *panel) register(session *http.Cookie, device *authenticator, proof body) *httptest.ResponseRecorder {
	p.Helper()
	var asked offer
	p.post("second-step/passkey", session, with(proof), &asked)
	done := p.post("second-step/passkey/confirm", session, body{"id": asked.ID, "response": device.create(p.T, asked.Options.Challenge)}, nil)
	renewed(session, done)
	return done
}

func (p *panel) challenge() offer {
	p.Helper()
	var asked offer
	p.post("login/passkey", nil, with(nil), &asked)
	if asked.ID == "" || asked.Options.RpID != "admin.bindnet.local.com" {
		p.Fatalf("desafio: %+v", asked)
	}
	return asked
}

func reply(id string, response body) body {
	return body{"passkey": body{"id": id, "response": response}}
}

func TestPasskeyEntersOncePerChallenge(t *testing.T) {
	p := open(t)
	device := newAuthenticator(t, origin)
	if done := p.register(p.enter(nil), device, nil); done.Code != http.StatusOK {
		t.Fatalf("registo: %d %s", done.Code, done.Body)
	}
	missing := p.login(nil)
	p.refuses("so com a senha", missing, http.StatusForbidden)
	if missing.Header().Get("Bindnet-Second-Step") != "passkey, recovery" {
		t.Fatalf("meios: %v", missing.Header())
	}
	asked := p.challenge()
	response := device.get(t, asked.Options.Challenge)
	p.enter(reply(asked.ID, response))
	p.refuses("desafio reutilizado", p.login(reply(asked.ID, response)), http.StatusForbidden)
	p.refuses("resposta antiga num desafio novo", p.login(reply(p.challenge().ID, response)), http.StatusForbidden)
	p.refuses("desafio sem senha", p.post("login/passkey", nil, body{"username": "admin", "password": "errada"}, nil), http.StatusUnauthorized)
}

func TestPasskeyRefusesOtherOriginsAndDevices(t *testing.T) {
	p := open(t)
	session, device := p.enter(nil), newAuthenticator(t, origin)
	for _, bad := range []string{"https://bindnet.local.com", "https://nginx.local.com", "http://admin.bindnet.local.com", "https://admin.bindnet.local.com.exemplo.com", "https://10.91.0.1"} {
		if done := p.register(session, newAuthenticator(t, bad), nil); done.Code != http.StatusUnprocessableEntity {
			t.Errorf("registo a partir de %s: %d", bad, done.Code)
		}
	}
	p.enter(nil) // nada ficou ligado
	p.register(session, device, nil)
	for _, bad := range []string{"https://bindnet.local.com", "http://admin.bindnet.local.com", "https://exemplo.com"} {
		asked := p.challenge()
		device.origin = bad
		p.refuses("origem "+bad, p.login(reply(asked.ID, device.get(t, asked.Options.Challenge))), http.StatusForbidden)
	}
	device.origin, device.rpID = origin, "bindnet.local.com"
	asked := p.challenge()
	p.refuses("outro RP ID", p.login(reply(asked.ID, device.get(t, asked.Options.Challenge))), http.StatusForbidden)
	device.rpID = "admin.bindnet.local.com"

	asked = p.challenge()
	p.refuses("chave de outra conta", p.login(reply(asked.ID, newAuthenticator(t, origin).get(t, asked.Options.Challenge))), http.StatusForbidden)
	stranger := newAuthenticator(t, origin)
	stranger.id = device.id
	asked = p.challenge()
	p.refuses("assinatura de outra chave", p.login(reply(asked.ID, stranger.get(t, asked.Options.Challenge))), http.StatusForbidden)
	for _, broken := range []body{nil, {"id": 7}, {"id": "a", "rawId": "a", "type": "public-key", "response": body{}}} {
		p.refuses("resposta partida", p.login(reply(p.challenge().ID, broken)), http.StatusForbidden)
	}
	asked = p.challenge()
	p.enter(reply(asked.ID, device.get(t, asked.Options.Challenge)))
}

func TestClonedPasskeyIsRefused(t *testing.T) {
	p := open(t)
	device := newAuthenticator(t, origin)
	p.register(p.enter(nil), device, nil)
	device.counter = 50
	asked := p.challenge()
	p.enter(reply(asked.ID, device.get(t, asked.Options.Challenge)))
	device.counter = 10
	asked = p.challenge()
	p.refuses("contador para tras", p.login(reply(asked.ID, device.get(t, asked.Options.Challenge))), http.StatusForbidden)
}
