package projects

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/auth"
)

func TestBeaconProvesTheComputer(t *testing.T) {
	secret := strings.Repeat("ab", 24)
	ctx := context.Background()
	if b := (Beacon{Port: beacon(t, secret), Secret: secret}); !b.proven(ctx, "127.0.0.1") {
		t.Fatal("o mesmo segredo devia provar")
	}
	for name, b := range map[string]Beacon{
		"outro segredo":  {Port: beacon(t, strings.Repeat("cd", 24)), Secret: secret},
		"resposta curta": {Port: beacon(t, "ab"), Secret: secret},
		"sem segredo":    {Port: beacon(t, ""), Secret: ""},
		"porta fechada":  {Port: 1, Secret: secret},
		"do backend":     {Port: 8090, Secret: secret},
	} {
		if b.proven(ctx, "127.0.0.1") {
			t.Errorf("%s: nao devia provar", name)
		}
	}
}

func TestReportIsCleaned(t *testing.T) {
	key := strings.Repeat("0a", 16)
	got := acceptable([]Running{
		{Key: key, Name: "loja\x00\n", Folder: strings.Repeat("á", 500), Port: 5173},
		{Key: key, Name: "base", Port: 5432},
		{Key: "../../etc", Name: "x", Port: 3000},
		{Key: key, Name: "ssh", Port: 22},
	})
	if len(got) != 1 || got[0].Name != "loja" || len([]rune(got[0].Folder)) != 200 {
		t.Fatalf("inesperado: %+v", got)
	}
	many := make([]Running, 500)
	for i := range many {
		many[i] = Running{Key: key, Port: 10001 + i}
	}
	if got := acceptable(many); len(got) != maxRunning {
		t.Fatalf("o limite devia ser %d: %d", maxRunning, len(got))
	}
}

func TestSuggestAvoidsUsedNames(t *testing.T) {
	used := map[string]bool{"loja": true, "loja-dev": true}
	free := func(name string) bool { return !used[name] }
	for name, want := range map[string]string{"api": "api", "loja": "loja-dev-2", "admin": "admin-dev", "Não Serve": "projeto"} {
		if got := suggest(name, free); got != want {
			t.Errorf("%s: %q, esperava %q", name, got, want)
		}
	}
}

func TestRoutesNeedASession(t *testing.T) {
	mux := http.NewServeMux()
	RegisterRoutes(mux, &auth.Administrator{SecretHex: strings.Repeat("00", 32)}, NewService(Options{}), nil)
	for _, route := range []string{"GET /api/projects", "PUT /api/projects/computer", "POST /api/projects", "PATCH /api/projects/1", "DELETE /api/projects/1"} {
		method, path, _ := strings.Cut(route, " ")
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest(method, path, strings.NewReader("{}")))
		if recorder.Code != http.StatusUnauthorized {
			t.Errorf("%s sem sessão respondeu %d", route, recorder.Code)
		}
	}
}
