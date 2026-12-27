package folders

import (
	"encoding/json"
	"io"
	"net/http"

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

func registerPeer(mux *http.ServeMux, s *Service, pairings *pairing.Service) {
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
		var m message
		if json.Unmarshal(body, &m) != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		if err := s.receive(r.Context(), p, m); err != nil {
			http.Error(w, err.Error(), statusOf(err))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/mesh/pairing/{id}/folder/{share}", func(w http.ResponseWriter, r *http.Request) {
		p, err := pairings.SignedLive(r, r.PathValue("id"), nil)
		if err != nil {
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		}
		if relay.Upgrading(w, r) {
			s.serve(w, r, &relay.Stream{Folder: r.PathValue("share"), Pairing: p.ID, Medium: mediumOf(r), Incoming: true})
		}
	})
	// Quem tem o bilhete ja passou pela sessao: assim o programa pode ligar-se
	// pelo caminho mais curto sem la mandar a sessao.
	mux.HandleFunc("GET /api/folders/stream/{ticket}", func(w http.ResponseWriter, r *http.Request) {
		s.relay.Attach(w, r, r.PathValue("ticket"))
	})
}
