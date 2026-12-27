package device

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func entering(cookie *http.Cookie) *http.Request {
	r := httptest.NewRequest("POST", "/api/auth/login", nil)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	return r
}

func TestABrowserThatEnteredBeforeHasItsOwnCount(t *testing.T) {
	known, secret, now := &Known{}, []byte("segredo das sessoes"), time.Now()
	if _, _, is := known.Reserve(entering(nil), secret, now); is {
		t.Fatal("quem nunca entrou conta na global")
	}
	w := httptest.NewRecorder()
	known.Remember(w, entering(nil), secret, true)
	cookie := w.Result().Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/api/auth" {
		t.Fatalf("cookie fraco: %+v", cookie)
	}
	for i := 0; i < attempts; i++ {
		if _, allowed, is := known.Reserve(entering(cookie), secret, now); !allowed || !is {
			t.Fatalf("tentativa %d recusada", i)
		}
	}
	if wait, allowed, is := known.Reserve(entering(cookie), secret, now); allowed || !is || wait <= 0 {
		t.Fatal("a conta do browser tambem tem limite")
	}
	if _, allowed, _ := known.Reserve(entering(cookie), secret, now.Add(window)); !allowed {
		t.Fatal("a conta volta ao fim da janela")
	}
	// Entrar outra vez limpa a conta e mantem o mesmo identificador.
	again := httptest.NewRecorder()
	known.Remember(again, entering(cookie), secret, false)
	if got := again.Result().Cookies()[0].Value; got != cookie.Value || len(known.counts) != 0 {
		t.Fatalf("identificador trocado ou conta por limpar: %q", got)
	}
}

func TestOnlyThisPanelMakesKnownBrowsers(t *testing.T) {
	known, secret, now := &Known{}, []byte("segredo das sessoes"), time.Now()
	w := httptest.NewRecorder()
	known.Remember(w, entering(nil), secret, false)
	good := w.Result().Cookies()[0]
	name, signature, _ := strings.Cut(good.Value, ".")
	for _, value := range []string{"", ".", name, name + ".", name + "." + strings.Repeat("0", 64), strings.Repeat("a", 32) + "." + signature, good.Value + "x", strings.Repeat("é", 5000)} {
		forged := &http.Cookie{Name: cookieName, Value: value}
		if _, _, is := known.Reserve(entering(forged), secret, now); is {
			t.Fatalf("cookie forjado aceite: %q", value)
		}
	}
	// Trocar o segredo das sessoes (terminar todas) esquece os browsers.
	if _, _, is := known.Reserve(entering(good), []byte("outro segredo"), now); is {
		t.Fatal("o cookie devia deixar de valer com o segredo")
	}
	// Mesmo com muitos browsers conhecidos, a memoria tem teto.
	for i := 0; i < 2*maxKnown; i++ {
		fresh := httptest.NewRecorder()
		known.Remember(fresh, entering(nil), secret, false)
		known.Reserve(entering(fresh.Result().Cookies()[0]), secret, now)
	}
	if len(known.counts) > maxKnown {
		t.Fatalf("contas a mais: %d", len(known.counts))
	}
}
