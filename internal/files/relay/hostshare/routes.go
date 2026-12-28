package hostshare

import (
	"encoding/json"
	"net/http"

	"bindnet/backend/internal/files/reply"
)

// RegisterRoutes: escolher e criar (painel, com sessao). Retirar e publicar usam as rotas do relay.
func (s *Service) RegisterRoutes(mux *http.ServeMux, session func(http.HandlerFunc) http.HandlerFunc, gateway func(*http.Request) bool, record func(*http.Request, map[string]any)) {
	mux.HandleFunc("GET /api/files/relay/host-shares/browse", session(func(w http.ResponseWriter, r *http.Request) {
		listing, err := s.Browse(r.URL.Query().Get("path"))
		reply.JSONStatus(w, listing, err, http.StatusBadRequest)
	}))
	mux.HandleFunc("POST /api/files/relay/host-shares", session(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Path   string `json:"path"`
			Public bool   `json:"public"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&req) != nil {
			http.Error(w, "corpo invalido", http.StatusBadRequest)
			return
		}
		if req.Public && !gateway(r) {
			http.Error(w, "configure primeiro o gateway da malha (link Pangolin) em Bindnets", http.StatusConflict)
			return
		}
		id, err := s.Share(r.Context(), req.Path, req.Public)
		if err == nil {
			record(r, map[string]any{"path": req.Path, "public": req.Public})
		}
		reply.JSONStatus(w, map[string]string{"id": id}, err, http.StatusBadRequest)
	}))
}
