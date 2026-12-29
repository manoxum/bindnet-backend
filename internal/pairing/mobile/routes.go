package mobile

import (
	"io"
	"net/http"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing/respond"
)

// RegisterRoutes regista o convite (QR) e os servicos a libertar.
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, s *Phones) {
	mux.HandleFunc("GET /api/mesh/mobile-services", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		names, err := s.Resolvable(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		respond.JSON(w, http.StatusOK, names)
	}))
	mux.HandleFunc("GET /api/mesh/mobile-invite", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		invite, err := s.Invite(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		respond.JSON(w, http.StatusOK, invite)
	}))
	// Enquanto a janela do QR esta aberta, o painel da sinal; ao fecha-la, o
	// computador deixa logo de atender desconhecidos.
	mux.HandleFunc("POST /api/mesh/mobile-invite/shown", auth.RequireSession(admin, func(w http.ResponseWriter, _ *http.Request) {
		if s.Direct != nil {
			s.Direct.Show()
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("DELETE /api/mesh/mobile-invite", auth.RequireSession(admin, func(w http.ResponseWriter, _ *http.Request) {
		if s.Direct != nil {
			s.Direct.Hide()
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}

// RegisterPeerRoutes regista o que o celular chama sem sessao.
func RegisterPeerRoutes(mux *http.ServeMux, s *Phones) {
	registerCertificateRoute(mux, s)
	// O celular (que nao recebe ligacoes) le aqui a decisao do dono.
	mux.HandleFunc("GET /api/mesh/pairing/{id}/accept", func(w http.ResponseWriter, r *http.Request) {
		reply, status := s.Accepted(r.Context(), r.PathValue("id"))
		if status != http.StatusOK {
			http.Error(w, "emparelhamento desconhecido", status)
			return
		}
		respond.JSON(w, http.StatusOK, reply)
	})
	// Assinado com a chave do emparelhamento (ver Watch).
	mux.HandleFunc("POST /api/mesh/pairing/{id}/watch", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<10))
		if err != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		if status, err := s.Watch(w, r, r.PathValue("id"), body); err != nil {
			http.Error(w, err.Error(), status)
		}
	})
}
