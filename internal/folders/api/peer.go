package api

import (
	"encoding/json"
	"io"
	"net/http"

	"bindnet/backend/internal/folders"
	"bindnet/backend/internal/folders/relay"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
)

// mediumOf diz por que meio chegou o pedido do outro no.
func mediumOf(r *http.Request) string {
	if r.Header.Get("X-Bindnet-Channel") != "direct" {
		return media.Gateway
	}
	return media.Of(pairing.RequestSource(r))
}

func registerPeer(mux *http.ServeMux, s *folders.Service, pairings *pairing.Service) {
	mux.HandleFunc("POST /api/mesh/pairing/{id}/folders", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<10))
		if err != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		p, err := pairings.SignedLive(r, r.PathValue("id"), body)
		if err != nil {
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		}
		var m folders.Message
		if json.Unmarshal(body, &m) != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		if err := s.Receive(r.Context(), p, m); err != nil {
			http.Error(w, err.Error(), folders.StatusOf(err))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// O celular nao recebe os avisos: pergunta. A resposta vai assinada.
	mux.HandleFunc("GET /api/mesh/pairing/{id}/folders", func(w http.ResponseWriter, r *http.Request) {
		p, err := pairings.SignedLive(r, r.PathValue("id"), nil)
		if err != nil {
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		}
		if !p.Mobile {
			http.NotFound(w, r)
			return
		}
		list, err := s.ForPhone(r.Context(), p)
		if err != nil {
			http.Error(w, "erro interno", http.StatusInternalServerError)
			return
		}
		pairing.WriteSigned(w, r, p, map[string]any{"folders": list})
	})
	mux.HandleFunc("GET /api/mesh/pairing/{id}/folder/{share}", func(w http.ResponseWriter, r *http.Request) {
		p, err := pairings.SignedLive(r, r.PathValue("id"), nil)
		if err != nil {
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		}
		if relay.Upgrading(w, r) {
			s.Serve(w, r, &relay.Stream{Folder: r.PathValue("share"), Pairing: p.ID, Medium: mediumOf(r), Incoming: true})
		}
	})
	// Sem sessao: quem tem o bilhete ja passou por ela.
	mux.HandleFunc("GET /api/folders/stream/{ticket}", func(w http.ResponseWriter, r *http.Request) {
		s.Attach(w, r, r.PathValue("ticket"))
	})
}
