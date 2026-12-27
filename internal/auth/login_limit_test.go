package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLoginLimiterWindow(t *testing.T) {
	limiter, now := &loginLimiter{}, time.Now()
	for i := 0; i < loginMaxFailures; i++ {
		if _, ok := limiter.reserve(now); !ok {
			t.Fatalf("tentativa %d deveria passar", i+1)
		}
	}
	if wait, ok := limiter.reserve(now.Add(time.Second)); ok || wait != loginWindow-time.Second {
		t.Fatalf("deveria recusar ate ao fim da janela: ok=%v espera=%v", ok, wait)
	}
	if _, ok := limiter.reserve(now.Add(loginWindow)); !ok {
		t.Fatal("a janela seguinte deveria aceitar de novo")
	}
}

func TestLoginBlocksGuessing(t *testing.T) {
	admin, err := newAdministrator("admin", "senha-de-teste")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	RegisterRoutes(mux, admin, &testAudit{})
	login := func(username, forwarded string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"`+username+`","password":"senha-de-teste"}`))
		req.Header.Set("X-Forwarded-For", forwarded)
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, req)
		return recorder
	}
	// Utilizador errado falha sem calcular o hash: o teste fica rapido.
	login("outro", "10.0.0.1")
	if login("admin", "10.0.0.1").Code != http.StatusNoContent {
		t.Fatal("um erro isolado nao pode impedir o login")
	}
	for i := 0; i < loginMaxFailures; i++ {
		if code := login("outro", "10.0.0.1").Code; code != http.StatusUnauthorized {
			t.Fatalf("tentativa %d: status %d", i+1, code)
		}
	}
	// Outro IP e as credenciais certas tambem esperam: o limite nao se contorna.
	blocked := login("admin", "10.0.0.2")
	if blocked.Code != http.StatusTooManyRequests || blocked.Header().Get("Retry-After") == "" {
		t.Fatalf("esperava 429 com Retry-After, recebeu %d", blocked.Code)
	}
}

// Quem gasta a conta global, de fora, nao deixa a porta o browser que ja entrou.
func TestAKnownBrowserStillEntersWhenTheGlobalCountIsSpent(t *testing.T) {
	admin, err := newAdministrator("admin", "senha-de-teste")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	RegisterRoutes(mux, admin, &testAudit{})
	login := func(username string, cookies []*http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"`+username+`","password":"senha-de-teste"}`))
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, req)
		return recorder
	}
	owner := login("admin", nil).Result().Cookies()
	for i := 0; i < loginMaxFailures; i++ {
		login("outro", nil)
	}
	if code := login("admin", nil).Code; code != http.StatusTooManyRequests {
		t.Fatalf("um browser desconhecido devia esperar: %d", code)
	}
	if code := login("admin", owner).Code; code != http.StatusNoContent {
		t.Fatalf("o browser que ja entrou ficou a porta: %d", code)
	}
	// Entrar com a conta propria nao devolve tentativas a quem esta de fora.
	if code := login("admin", nil).Code; code != http.StatusTooManyRequests {
		t.Fatalf("a conta global nao devia ter sido limpa: %d", code)
	}
}
