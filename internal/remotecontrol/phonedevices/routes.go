package phonedevices

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing"
)

const maxBody = 4 << 10

func reply(w http.ResponseWriter, value any, err error) {
	if err != nil {
		http.Error(w, err.Error(), statusOf(err))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(value)
}

func statusOf(err error) int {
	switch {
	case errors.Is(err, pairing.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, errGrant):
		return http.StatusConflict
	}
	return http.StatusBadRequest
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(target) != nil {
		http.Error(w, "corpo inválido", http.StatusBadRequest)
		return false
	}
	return true
}

// RegisterRoutes liga o painel (com sessao) e o celular (assinado).
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, s *Service, phones Phones, aud *audit.Client) {
	registerPhone(mux, s, phones)
	const path = "/api/phone-devices"
	record := func(r *http.Request, event, id, device string) {
		user, _ := auth.SessionUser(r, admin)
		aud.Record(r.Context(), event, user, map[string]any{"section": "phone-devices", "id": id, "device": device})
	}
	mux.HandleFunc("GET "+path, auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		view, err := s.View(r.Context())
		reply(w, view, err)
	}))
	mux.HandleFunc("PUT "+path+"/nodes/{id}/camera", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var body Wish
		if !decode(w, r, &body) {
			return
		}
		wish, err := s.Adjust(r.Context(), r.PathValue("id"), body)
		reply(w, wish, err)
	}))
	mux.HandleFunc("POST "+path+"/nodes/{id}/{device}/{action}", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		id, device, action := r.PathValue("id"), r.PathValue("device"), r.PathValue("action")
		if !known(device) {
			http.NotFound(w, r)
			return
		}
		var grant Grant
		var err error
		switch action {
		case "request":
			var body struct {
				Minutes  int    `json:"minutes"`
				Password string `json:"password"`
			}
			if !decode(w, r, &body) {
				return
			}
			grant, err = s.Ask(r.Context(), id, device, body.Minutes, body.Password)
		case "stop":
			grant, err = s.Stop(r.Context(), id, device)
		case "end":
			grant, err = s.End(r.Context(), id, device)
		default:
			http.NotFound(w, r)
			return
		}
		if err == nil {
			record(r, "phone_device_"+action, id, device)
		}
		reply(w, grant, err)
	}))
}

// Phones confere os pedidos assinados de um celular.
type Phones interface {
	SignedMobile(r *http.Request, id string, body []byte) (pairing.Pairing, error)
}

func registerPhone(mux *http.ServeMux, s *Service, phones Phones) {
	const path = "/api/mesh/pairing/{id}/devices"
	signed := func(w http.ResponseWriter, r *http.Request, body []byte) (pairing.Pairing, bool) {
		p, err := phones.SignedMobile(r, r.PathValue("id"), body)
		if err != nil {
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
		}
		return p, err == nil
	}
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		p, ok := signed(w, r, nil)
		if !ok {
			return
		}
		view, err := s.phoneView(r.Context(), p.ID)
		if err != nil {
			http.Error(w, "erro interno", http.StatusInternalServerError)
			return
		}
		pairing.WriteSigned(w, r, p, view)
	})
	mux.HandleFunc("POST "+path, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		p, ok := signed(w, r, body)
		if !ok {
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
}
