package panel

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"bindnet/backend/internal/pairing"
)

// Ver, escolher e parar repasses exige sessao do painel.
func TestRoutesRequireSession(t *testing.T) {
	mux := http.NewServeMux()
	pairing.RegisterRoutes(mux, nil, pairing.NewService(nil, "", nil), nil) // sem conflito com as rotas do emparelhamento
	RegisterRoutes(mux, nil, nil, nil, nil)
	for _, route := range [][2]string{{"GET", "/api/mesh/relays"}, {"PUT", "/api/mesh/pairings/x/relay"}, {"DELETE", "/api/mesh/pairings/x/relay?service=y"}} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(route[0], route[1], nil))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: %d", route[0], route[1], w.Code)
		}
	}
}
