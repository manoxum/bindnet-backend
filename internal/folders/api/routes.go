// Package api e a porta HTTP das pastas partilhadas: a do painel e do programa de
// computador (sessao), a do outro no (assinada) e as ligacoes (bilhete).
package api

import (
	"encoding/json"
	"io"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/folders"
	"bindnet/backend/internal/pairing"
)

func reply(w http.ResponseWriter, value any, err error) {
	if err != nil {
		http.Error(w, err.Error(), folders.StatusOf(err))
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

// asked fica so com o que o programa escolhe; o resto decide-se aqui.
func asked(f folders.Folder) folders.Folder {
	return folders.Folder{ID: f.ID, PairingID: f.PairingID, Name: f.Name, Write: f.Write, Gateway: f.Gateway, Removable: f.Removable, Minutes: f.Minutes}
}

// RegisterRoutes liga a API do painel e do programa de computador (sessao), a
// do outro no (assinada) e as ligacoes (bilhete).
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, s *folders.Service, pairings *pairing.Service, aud *audit.Client) {
	session := func(pattern string, handle http.HandlerFunc) {
		mux.HandleFunc(pattern, auth.RequireSession(admin, handle))
	}
	record := func(r *http.Request, event string, f folders.Folder) {
		user, _ := auth.SessionUser(r, admin)
		aud.Record(r.Context(), event, user, map[string]any{"section": "folders", "id": f.PairingID, "folder": f.Name, "write": f.Write, "gateway": f.Gateway, "direction": f.Direction})
	}
	session("GET /api/folders", func(w http.ResponseWriter, r *http.Request) {
		list, _, err := s.All(r.Context())
		reply(w, map[string]any{"folders": list, "agent": s.Status()}, err)
	})
	session("POST /api/folders", func(w http.ResponseWriter, r *http.Request) {
		var body folders.Folder
		if !decode(w, r, &body) {
			return
		}
		f, err := s.Offer(r.Context(), asked(body))
		if err == nil {
			record(r, "folder_offer", f)
		}
		reply(w, f, err)
	})
	session("POST /api/folders/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		id, action := r.PathValue("id"), r.PathValue("action")
		var f folders.Folder
		var err error
		switch action {
		case "accept":
			f, err = s.Accept(r.Context(), id, r.URL.Query().Get("link") != "no")
		case "link", "unlink":
			f, err = s.Link(r.Context(), id, action == "link")
		case "end":
			f, err = s.End(r.Context(), id)
		case "gateway-on", "gateway-off":
			f, err = s.SetGateway(r.Context(), id, action == "gateway-on")
		case "terms":
			var body struct {
				Write   bool `json:"write"`
				Minutes *int `json:"minutes"`
			}
			if !decode(w, r, &body) {
				return
			}
			f, err = s.SetTerms(r.Context(), id, body.Write, body.Minutes)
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
		share := r.URL.Query().Get("place")
		if len(share) > 64 {
			http.Error(w, "partilha inválida", http.StatusBadRequest)
			return
		}
		if !s.Choose(share) {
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
