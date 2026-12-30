package api

import (
	"encoding/json"
	"io"
	"net/http"

	"bindnet/backend/internal/folders"
	"bindnet/backend/internal/folders/relay"
	"bindnet/backend/internal/pairing"
)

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
		w = pairing.Refusing(w, r, p) // a resposta e a mesma por qualquer caminho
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
		list, mine, err := s.ForPhone(r.Context(), p)
		if err != nil {
			http.Error(w, "erro interno", http.StatusInternalServerError)
			return
		}
		pairing.WriteSigned(w, r, p, map[string]any{"folders": list, "mine": mine})
	})
	// O celular tambem nao recebe ligacoes: pergunta se alguem quer abrir uma pasta sua.
	mux.HandleFunc("GET /api/mesh/pairing/{id}/folders/calls", func(w http.ResponseWriter, r *http.Request) {
		p, err := pairings.SignedLive(r, r.PathValue("id"), nil)
		if err != nil {
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		}
		if !p.Mobile {
			http.NotFound(w, r)
			return
		}
		// wait=0: responde ja. E o que o celular usa com os computadores que nao estao em uso,
		// para nao lhes ficar com um pedido preso; a chamada continua pendente ate a consulta seguinte.
		var calls []string
		if r.URL.Query().Get("wait") == "0" {
			calls = s.PhoneCalls(p.ID)
		} else {
			calls = s.WaitPhone(r.Context(), p.ID)
		}
		pairing.WriteSigned(w, r, p, map[string]any{"calls": calls})
	})
	mux.HandleFunc("GET /api/mesh/pairing/{id}/folder/{share}", func(w http.ResponseWriter, r *http.Request) {
		p, err := pairings.SignedLive(r, r.PathValue("id"), nil)
		if err != nil {
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		}
		if relay.Upgrading(w, r) {
			s.Serve(w, r, &relay.Stream{Folder: r.PathValue("share"), Pairing: p.ID, Medium: pairings.RequestMedium(r.Context(), r, p), Incoming: true})
		}
	})
	// Sem sessao: quem tem o bilhete ja passou por ela.
	mux.HandleFunc("GET /api/folders/stream/{ticket}", func(w http.ResponseWriter, r *http.Request) {
		s.Attach(w, r, r.PathValue("ticket"))
	})
}
