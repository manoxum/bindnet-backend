package auth

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecureCookieOnlyForBrowsersOverTLS(t *testing.T) {
	for _, tc := range []struct {
		proto, fetch, name string
		secure             bool
	}{
		{"https", "same-origin", secureCookieName, true},
		{"https", "", sessionCookieName, true},
		{"http", "", sessionCookieName, false},
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
		r.Header.Set("X-Forwarded-Proto", tc.proto)
		if tc.fetch != "" {
			r.Header.Set("Sec-Fetch-Site", tc.fetch)
		}
		w := httptest.NewRecorder()
		setSessionCookie(w, r, "x")
		if got := w.Result().Cookies(); len(got) != 1 || got[0].Name != tc.name || got[0].Secure != tc.secure {
			t.Fatalf("%+v: %+v", tc, got)
		}
	}
}

func TestLeavingEndsCopiesOfTheSession(t *testing.T) {
	t.Setenv("ADMIN_USERNAME", "admin")
	t.Setenv("ADMIN_PASSWORD", "senha-de-teste")
	path := filepath.Join(t.TempDir(), "admin.json")
	admin, err := loadOrCreateAdminAt(path)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	RegisterRoutes(mux, admin, &testAudit{})
	visit := func(admin *Administrator, token string) bool {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(&http.Cookie{Name: secureCookieName, Value: token})
		_, ok := SessionUser(r, admin)
		return ok
	}
	left, other := testToken(t, admin), testToken(t, admin)
	r := httptest.NewRequest(http.MethodPost, "/api/auth/logout", strings.NewReader(""))
	r.AddCookie(&http.Cookie{Name: secureCookieName, Value: left})
	mux.ServeHTTP(httptest.NewRecorder(), r)

	reloaded, err := loadOrCreateAdminAt(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range []*Administrator{admin, reloaded} {
		if visit(a, left) || !visit(a, other) {
			t.Fatal("sair termina essa sessao, tambem depois de reiniciar, e so essa")
		}
	}
}
