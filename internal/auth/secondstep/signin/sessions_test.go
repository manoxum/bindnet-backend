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

// Ligar o segundo passo deixa de fora quem ja tinha uma sessao, aberta so com a
// senha; quem o ligou continua dentro, com uma sessao nova.
func TestEnablingTheSecondStepEndsOlderSessions(t *testing.T) {
	p := open(t)
	stolen := p.enter(nil)
	mine := p.enter(nil)
	before := *mine
	secret, _ := p.enableCode(mine, nil)
	if code := p.me(stolen); code != http.StatusUnauthorized {
		t.Errorf("a sessao aberta antes de ligar o segundo passo continua a valer: %d", code)
	}
	if p.me(&before) != http.StatusUnauthorized || p.me(mine) != http.StatusOK || !p.recorded("sessions_ended") {
		t.Error("quem ligou devia continuar dentro, so com a sessao nova")
	}
	// Um segundo meio ja nao termina nada: quem esta dentro entrou com o segundo passo.
	other := p.enter(body{"code": code(secret, 1)})
	p.later()
	if done := p.register(mine, newAuthenticator(t, origin), body{"code": code(secret, 0)}); done.Code != http.StatusOK || p.me(other) != http.StatusOK {
		t.Errorf("o segundo meio nao devia terminar sessoes: %d", done.Code)
	}
}

// Um token antigo, sem identificador, deixa de valer quando o segundo passo fica ligado.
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

// sessionOf devolve a sessao que a resposta abre; o outro cookie so conta tentativas.
func sessionOf(answer *httptest.ResponseRecorder) *http.Cookie {
	for _, cookie := range answer.Result().Cookies() {
		if cookie.Name == "bindnet_session" && cookie.Value != "" {
			return cookie
		}
	}
	return nil
}

// renewed troca a sessao pela que a resposta trouxer: ligar o primeiro meio
// termina as outras e da uma nova a quem o ligou.
func renewed(session *http.Cookie, answer *httptest.ResponseRecorder) {
	if kept := sessionOf(answer); kept != nil && session != nil {
		*session = *kept
	}
}
