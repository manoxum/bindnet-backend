package projects

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
)

// RegisterRoutes: tudo com sessao do painel, como a pagina Nginx.
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, s *Service, aud *audit.Client) {
	handle := func(pattern string, run func(r *http.Request, user string) (any, error)) {
		mux.HandleFunc(pattern, auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
			user, _ := auth.SessionUser(r, admin)
			value, err := run(r, user)
			if err != nil {
				writeError(w, err)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(value)
		}))
	}
	handle("GET /api/projects", func(r *http.Request, _ string) (any, error) { return s.View(r.Context()) })
	handle("PUT /api/projects/computer", func(r *http.Request, _ string) (any, error) {
		var report Report
		if err := read(r, &report); err != nil {
			return nil, err
		}
		return s.Computer(r.Context(), report)
	})
	handle("POST /api/projects", func(r *http.Request, user string) (any, error) {
		var request Request
		if err := read(r, &request); err != nil {
			return nil, err
		}
		published, err := s.Publish(r.Context(), request)
		if err == nil {
			aud.Record(r.Context(), "project_published", user, map[string]any{"domain": published.Domain, "port": published.Port, "pinned": published.Pinned})
		}
		return published, err
	})
	handle("PATCH /api/projects/{id}", func(r *http.Request, user string) (any, error) {
		var body struct {
			Pinned *bool `json:"pinned"`
		}
		if err := read(r, &body); err != nil || body.Pinned == nil {
			return nil, ErrInvalid
		}
		domain, err := s.Pin(r.Context(), r.PathValue("id"), *body.Pinned)
		if err == nil {
			aud.Record(r.Context(), "project_pinned", user, map[string]any{"domain": domain, "pinned": *body.Pinned})
		}
		return map[string]bool{"ok": true}, err
	})
	handle("DELETE /api/projects/{id}", func(r *http.Request, user string) (any, error) {
		domain, err := s.Stop(r.Context(), r.PathValue("id"))
		if err == nil {
			aud.Record(r.Context(), "project_stopped", user, map[string]any{"domain": domain})
		}
		return map[string]bool{"ok": true}, err
	})
}

func read(r *http.Request, target any) error {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		return ErrInvalid
	}
	return nil
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusBadGateway
	switch {
	case errors.Is(err, ErrInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, ErrConflict), errors.Is(err, ErrElsewhere):
		status = http.StatusConflict
	}
	// O tipo do erro ja vai no codigo HTTP: a pessoa so le a explicacao.
	text := err.Error()
	for _, kind := range []error{ErrInvalid, ErrConflict} {
		text = strings.TrimPrefix(text, kind.Error()+": ")
	}
	http.Error(w, text, status)
}
