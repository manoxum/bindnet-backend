package tracecopies

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/auth/secondstep"
	"bindnet/backend/internal/trace"
)

// RegisterRoutes: so com a sessao do painel; ligar, apagar e recuperar pedem
// outra vez a senha (e o segundo passo), e ficam no rasto. Desligar nao pede.
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, s *Service, aud *audit.Client) {
	guard := func(next http.HandlerFunc) http.HandlerFunc { return auth.RequireSession(admin, next) }
	record := func(r *http.Request, event string, details map[string]any) {
		user, _ := auth.SessionUser(r, admin)
		details["section"] = "trace"
		aud.Record(r.Context(), event, user, details)
	}
	mux.HandleFunc("GET /api/trace/copies", guard(func(w http.ResponseWriter, r *http.Request) {
		copies, total, err := s.List(r.Context())
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"settings": s.Current(), "copies": copies, "totalBytes": total})
	}))
	mux.HandleFunc("PUT /api/trace/copies/settings", guard(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Settings Settings         `json:"settings"`
			Proof    secondstep.Proof `json:"proof"`
		}
		if !decode(w, r, &body) {
			return
		}
		next, err := normalize(body.Settings)
		// Desligar so desliga: mudar limites sem prova podia apagar o que ha.
		if !body.Settings.Enabled {
			next, err = s.Current(), nil
			next.Enabled = false
		} else if err == nil && !confirmed(w, r, admin, body.Proof) {
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := save(r.Context(), s.db, next); err != nil {
			fail(w, err)
			return
		}
		s.use(next)
		record(r, "trace_copies_changed", map[string]any{"enabled": next.Enabled, "keepHours": next.KeepHours,
			"maxFileMb": next.MaxFileMB, "maxTotalMb": next.MaxTotalMB, "filter": next.FilterMode})
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /api/trace/copies/erase", guard(func(w http.ResponseWriter, r *http.Request) {
		var proof secondstep.Proof
		if !decode(w, r, &proof) || !confirmed(w, r, admin, proof) {
			return
		}
		if err := s.Erase(r.Context()); err != nil {
			fail(w, err)
			return
		}
		record(r, "trace_copies_erased", map[string]any{})
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /api/trace/copies/{ref}/recover", guard(func(w http.ResponseWriter, r *http.Request) {
		var proof secondstep.Proof
		if !decode(w, r, &proof) || !confirmed(w, r, admin, proof) {
			return
		}
		found, file, err := s.Open(r.Context(), r.PathValue("ref"))
		if errors.Is(err, ErrGone) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		defer file.Close()
		trace.SetRef(r.Context(), found.Ref)
		record(r, "trace_copy_recovered", map[string]any{"name": found.Name, "size": found.Size})
		// Nunca o tipo do ficheiro: o browser guarda-o, nao o mostra.
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": found.Name}))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.Copy(w, file)
	}))
}

func decode(w http.ResponseWriter, r *http.Request, into any) bool {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(into) != nil {
		http.Error(w, "pedido invalido", http.StatusBadRequest)
		return false
	}
	return true
}

func confirmed(w http.ResponseWriter, r *http.Request, admin *auth.Administrator, proof secondstep.Proof) bool {
	if err := admin.Confirm(r, proof); err != nil {
		secondstep.Refuse(w, err)
		return false
	}
	return true
}

func fail(w http.ResponseWriter, err error) {
	log.Printf("[backend] copia temporaria: %v", err)
	http.Error(w, "nao foi possivel tratar a copia", http.StatusInternalServerError)
}
