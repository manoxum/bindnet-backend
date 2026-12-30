package remotecontrol

import (
	"encoding/json"
	"io"
	"net/http"

	"bindnet/backend/internal/auth"
)

func registerAgent(mux *http.ServeMux, admin *auth.Administrator, s *Service) {
	mux.HandleFunc("GET /api/remote-control/agent", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		body, err := s.WaitAgentNodes(r.Context(), r.URL.Query().Get("tag"))
		reply(w, json.RawMessage(body), err)
	}))
	mux.HandleFunc("PUT /api/remote-control/agent/status", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
		if err != nil || !json.Valid(body) {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		s.SetStatus(body)
		w.WriteHeader(http.StatusNoContent)
	}))
}
