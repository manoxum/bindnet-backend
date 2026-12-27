package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type testAudit struct {
	events []string
}

func (a *testAudit) Record(_ context.Context, event, _ string, _ map[string]any) {
	a.events = append(a.events, event)
}

func TestLoginPersistentCookieAndLogout(t *testing.T) {
	admin, err := newAdministrator("admin", "senha-de-teste")
	if err != nil {
		t.Fatal(err)
	}
	aud := &testAudit{}
	mux := http.NewServeMux()
	RegisterRoutes(mux, admin, aud)
	mux.HandleFunc("GET /protected", RequireSession(admin, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	invalid := httptest.NewRecorder()
	mux.ServeHTTP(invalid, httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"admin","password":"errada"}`)))
	if invalid.Code != http.StatusUnauthorized || len(invalid.Result().Cookies()) != 0 {
		t.Fatal("senha incorreta nao deve criar sessao persistente")
	}

	login := httptest.NewRecorder()
	mux.ServeHTTP(login, httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"admin","password":"senha-de-teste"}`)))
	// A sessao vem primeiro; o segundo cookie so conta tentativas (ver device).
	if login.Code != http.StatusNoContent || len(login.Result().Cookies()) != 2 {
		t.Fatalf("login nao criou sessao: status=%d", login.Code)
	}
	cookie := login.Result().Cookies()[0]
	if cookie.MaxAge != 400*24*60*60 || !cookie.HttpOnly || cookie.Expires.IsZero() {
		t.Fatal("login deve emitir cookie persistente protegido")
	}
	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.AddCookie(cookie)
	authenticated := httptest.NewRecorder()
	mux.ServeHTTP(authenticated, request)
	if authenticated.Code != http.StatusNoContent {
		t.Fatal("cookie persistente deve autenticar rotas protegidas")
	}

	logout := httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	request.AddCookie(cookie)
	mux.ServeHTTP(logout, request)
	cookies := logout.Result().Cookies()
	if logout.Code != http.StatusNoContent || len(cookies) != 1 || cookies[0].MaxAge != -1 || cookies[0].Value != "" || cookies[0].Path != cookie.Path {
		t.Fatal("sair deve remover o cookie persistente do mesmo escopo")
	}
	unauthenticated := httptest.NewRecorder()
	mux.ServeHTTP(unauthenticated, httptest.NewRequest(http.MethodGet, "/protected", nil))
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Fatal("rota protegida deve exigir login depois de remover o cookie")
	}
	if strings.Join(aud.events, ",") != "login,logout" {
		t.Fatalf("auditoria inesperada: %v", aud.events)
	}
}

func signedIn(t *testing.T, mux *http.ServeMux, name string) *http.Cookie {
	t.Helper()
	login := httptest.NewRecorder()
	mux.ServeHTTP(login, httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"username":"admin","password":"senha-de-teste"}`)))
	cookie := login.Result().Cookies()[0]
	cookie.Name = name
	return cookie
}

func status(mux *http.ServeMux, method, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	request, response := httptest.NewRequest(method, path, nil), httptest.NewRecorder()
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	mux.ServeHTTP(response, request)
	return response
}

// Sair termina as duas sessoes que o browser trouxer, e «terminar todas»
// acaba com as outras (incluindo os tokens antigos) sem por fora quem pediu.
func TestLogoutEndsEverySessionAndEndAllKeepsTheCaller(t *testing.T) {
	admin, err := newAdministrator("admin", "senha-de-teste")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	RegisterRoutes(mux, admin, &testAudit{})
	mux.HandleFunc("GET /protected", RequireSession(admin, func(w http.ResponseWriter, _ *http.Request) {}))

	first, second := signedIn(t, mux, secureCookieName), signedIn(t, mux, sessionCookieName)
	status(mux, http.MethodPost, "/api/auth/logout", first, second)
	if status(mux, http.MethodGet, "/protected", first).Code != http.StatusUnauthorized || status(mux, http.MethodGet, "/protected", second).Code != http.StatusUnauthorized {
		t.Fatal("sair deixou viva uma das sessões que o pedido trazia")
	}

	mine, other := signedIn(t, mux, sessionCookieName), signedIn(t, mux, sessionCookieName)
	legacy, _ := issueToken(session{Username: "admin"}, admin.secret())
	old := &http.Cookie{Name: sessionCookieName, Value: legacy}
	if status(mux, http.MethodGet, "/protected", old).Code != http.StatusOK {
		t.Fatal("o token antigo devia valer antes de terminar todas")
	}
	ended := status(mux, http.MethodPost, "/api/auth/sessions/end", mine)
	if ended.Code != http.StatusNoContent {
		t.Fatalf("terminar todas: %d", ended.Code)
	}
	for name, cookie := range map[string]*http.Cookie{"a outra sessão": other, "o token antigo": old, "o cookie anterior de quem pediu": mine} {
		if status(mux, http.MethodGet, "/protected", cookie).Code != http.StatusUnauthorized {
			t.Errorf("%s continua a valer", name)
		}
	}
	var kept *http.Cookie
	for _, cookie := range ended.Result().Cookies() {
		if cookie.Value != "" && strings.HasSuffix(cookie.Name, sessionCookieName) {
			kept = cookie
		}
	}
	if kept == nil || status(mux, http.MethodGet, "/protected", kept).Code != http.StatusOK {
		t.Fatal("quem pediu tem de continuar dentro, com uma sessão nova")
	}
	if status(mux, http.MethodPost, "/api/auth/sessions/end").Code != http.StatusUnauthorized {
		t.Fatal("sem sessão não se terminam as dos outros")
	}
}
