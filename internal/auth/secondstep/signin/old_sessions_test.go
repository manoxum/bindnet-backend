package signin_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
)

func (p *panel) me(session *http.Cookie) int {
	request, answer := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil), httptest.NewRecorder()
	request.AddCookie(session)
	p.mux.ServeHTTP(answer, request)
	return answer.Code
}

// Revisao: ligar o segundo passo devia deixar de fora quem ja tinha uma sessao
// (um cookie copiado). Hoje as sessoes anteriores continuam a valer.
func TestEnablingTheSecondStepEndsOlderSessions(t *testing.T) {
	p := open(t)
	stolen := p.enter(nil)
	mine := p.enter(nil)
	p.enableCode(mine, nil)
	if code := p.me(stolen); code != http.StatusUnauthorized {
		t.Errorf("a sessao aberta antes de ligar o segundo passo continua a valer: %d", code)
	}
}

// Revisao: um token antigo, sem identificador, entra sem segundo passo ate 2027-03-31.
func TestLegacyTokenSkipsTheSecondStep(t *testing.T) {
	p := open(t)
	p.enableCode(p.enter(nil), nil)
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"username":"admin"}`))
	mac := hmac.New(sha256.New, []byte{0x00, 0xff})
	mac.Write([]byte(payload))
	legacy := &http.Cookie{Name: "bindnet_session", Value: payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))}
	if code := p.me(legacy); code != http.StatusUnauthorized {
		t.Errorf("um token antigo sem identificador continua a valer com o segundo passo ligado: %d", code)
	}
}
