package linkrules

import (
	"encoding/json"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/files/reply"
)

// RegisterRoutes: o dono muda a senha e o prazo de um link seu (painel e janelas, com sessao).
func RegisterRoutes(mux *http.ServeMux, session func(http.HandlerFunc) http.HandlerFunc, s *Rules, exists func(r *http.Request, token string) bool, aud *audit.Client, admin *auth.Administrator) {
	mux.HandleFunc("PUT /api/files/links/{token}", session(func(w http.ResponseWriter, r *http.Request) {
		var change Change
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&change) != nil {
			http.Error(w, "corpo invalido", http.StatusBadRequest)
			return
		}
		token := r.PathValue("token")
		if !exists(r, token) {
			http.NotFound(w, r)
			return
		}
		if err := s.Set(r.Context(), token, change); err != nil {
			reply.JSONStatus(w, nil, err, http.StatusBadRequest)
			return
		}
		rule, err := s.Of(r.Context(), token)
		username, _ := auth.SessionUser(r, admin)
		aud.Record(r.Context(), "file_link_rules_set", username, map[string]any{"password": rule.Locked(), "expires": rule.Expires})
		reply.JSON(w, map[string]any{"locked": rule.Locked(), "expiresAt": rule.Expires}, err)
	}))
}
