package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"bindnet/backend/internal/auth/limits"
	"bindnet/backend/internal/auth/secondstep"
)

func TestConfirmAsksThePasswordAgainAndStopsGuessing(t *testing.T) {
	admin, err := newAdministrator("admin", "certa")
	if err != nil {
		t.Fatal(err)
	}
	opened, err := newSession("admin")
	if err != nil {
		t.Fatal(err)
	}
	admin.path = t.TempDir() + "/admin.json"
	entered := httptest.NewRecorder()
	if err := renew(entered, httptest.NewRequest(http.MethodPost, "/", nil), admin, opened); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/", nil)
	for _, cookie := range entered.Result().Cookies() {
		r.AddCookie(cookie)
	}
	status := func(request *http.Request, password string) int {
		var refusal *secondstep.Refusal
		if errors.As(admin.Confirm(request, secondstep.Proof{Password: password}), &refusal) {
			return refusal.Status
		}
		return http.StatusOK
	}
	if got := status(httptest.NewRequest(http.MethodPost, "/", nil), "certa"); got == http.StatusOK {
		t.Fatal("sem sessao nada se confirma")
	}
	if got := status(r, "certa"); got != http.StatusOK {
		t.Fatalf("a senha certa devia servir: %d", got)
	}
	for range limits.WindowAttempts {
		if got := status(r, "errada"); got != http.StatusForbidden {
			t.Fatalf("senha errada: %d", got)
		}
	}
	if got := status(r, "certa"); got != http.StatusTooManyRequests {
		t.Fatalf("depois do limite espera-se, mesmo com a senha certa: %d", got)
	}
}
