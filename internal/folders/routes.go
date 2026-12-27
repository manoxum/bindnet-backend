package folders

import (
	"encoding/json"
	"io"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/folders/relay"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
)

func reply(w http.ResponseWriter, value any, err error) {
	if err != nil {
		http.Error(w, err.Error(), statusOf(err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(value)
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(target) != nil {
		http.Error(w, "corpo inválido", http.StatusBadRequest)
		return false
	}
	return true
}

// RegisterRoutes liga a API do painel e do programa de computador (sessao), a
// do outro no (assinada) e as ligacoes (bilhete).
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, s *Service, pairings *pairing.Service, aud *audit.Client) {
	session := func(pattern string, handle http.HandlerFunc) {
		mux.HandleFunc(pattern, auth.RequireSession(admin, handle))
	}
	record := func(r *http.Request, event string, f Folder) {
		user, _ := auth.SessionUser(r, admin)
		aud.Record(r.Context(), event, user, map[string]any{"section": "folders", "id": f.PairingID, "folder": f.Name, "write": f.Write, "direction": f.Direction})
	}
	session("GET /api/folders", func(w http.ResponseWriter, r *http.Request) {
		folders, _, err := s.all(r.Context())
		reply(w, map[string]any{"folders": folders, "agent": s.Status()}, err)
	})
	session("POST /api/folders", func(w http.ResponseWriter, r *http.Request) {
		var body Folder
		if !decode(w, r, &body) {
			return
		}
		f, err := s.Offer(r.Context(), Folder{ID: body.ID, PairingID: body.PairingID, Name: body.Name, Write: body.Write, Minutes: body.Minutes})
		if err == nil {
			record(r, "folder_offer", f)
		}
		reply(w, f, err)
	})
	session("POST /api/folders/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		id, action := r.PathValue("id"), r.PathValue("action")
		var f Folder
		var err error
		switch action {
		case "accept":
			f, err = s.Accept(r.Context(), id, r.URL.Query().Get("link") != "no")
		case "link", "unlink":
			f, err = s.Link(r.Context(), id, action == "link")
		case "end":
			f, err = s.End(r.Context(), id)
		case "connect":
			ticket, err := s.Connect(r.Context(), id)
			reply(w, map[string]string{"ticket": ticket}, err)
			return
		default:
			http.NotFound(w, r)
			return
		}
		if err == nil {
			record(r, "folder_"+action, f)
		}
		reply(w, f, err)
	})
	session("POST /api/folders/choose", func(w http.ResponseWriter, r *http.Request) {
		if !s.Choose() {
			http.Error(w, "abra o programa Bindnet neste computador e entre na sessão", http.StatusConflict)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	session("GET /api/folders/agent", func(w http.ResponseWriter, r *http.Request) {
		view, err := s.WaitAgent(r.Context(), r.URL.Query().Get("tag"))
		reply(w, view, err)
	})
	session("PUT /api/folders/agent/status", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
		if err != nil || !json.Valid(body) {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		s.SetStatus(body)
		w.WriteHeader(http.StatusNoContent)
	})
	registerPeer(mux, s, pairings)
}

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
	// Sem sessao: quem tem o bilhete ja passou por ela.
	mux.HandleFunc("GET /api/folders/stream/{ticket}", func(w http.ResponseWriter, r *http.Request) {
		s.relay.Attach(w, r, r.PathValue("ticket"))
	})
}
