package trace

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/platform/requestip"
)

// page e o que o painel mostra; Next vazio (0) = nao ha mais.
type page struct {
	Events   []Event `json:"events"`
	Next     int64   `json:"next,omitempty"`
	KeepDays int     `json:"keepDays"`
}

// RegisterRoutes: so com a sessao do painel; nunca ha rota para outros nos, nem
// para apagar. A unica que acrescenta de fora e a das transferencias (ver transfers/).
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, l *Ledger, aud *audit.Client) {
	guard := func(next http.HandlerFunc) http.HandlerFunc { return auth.RequireSession(admin, next) }
	mux.HandleFunc("GET /api/trace", guard(func(w http.ResponseWriter, r *http.Request) {
		filter, err := parse(r.URL.Query())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		found, err := l.List(r.Context(), filter)
		if err != nil {
			reply(w, nil, err)
			return
		}
		days, err := l.KeepDays(r.Context())
		result := page{Events: found, KeepDays: days}
		if len(found) > 0 && len(found) == min(max(filter.Limit, 0), maxLimit) {
			result.Next = found[len(found)-1].Seq
		}
		reply(w, result, err)
	}))
	mux.HandleFunc("GET /api/trace/verify", guard(func(w http.ResponseWriter, r *http.Request) {
		check, err := l.Verify(r.Context())
		reply(w, check, err)
	}))
	mux.HandleFunc("PUT /api/trace/retention", guard(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			KeepDays int `json:"keepDays"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body) != nil {
			http.Error(w, "pedido invalido", http.StatusBadRequest)
			return
		}
		err := l.SetKeepDays(r.Context(), body.KeepDays)
		if errors.Is(err, ErrDays) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err == nil {
			user, _ := auth.SessionUser(r, admin)
			aud.Record(r.Context(), "trace_retention_changed", user, map[string]any{"section": "trace", "keepDays": body.KeepDays})
			recorded := l.Record(r.Context(), Event{Source: "backend", Channel: "trace", Action: "retention_changed", Direction: Local,
				Result: "ok", Actor: user, IP: requestip.ClientIP(r), Details: map[string]any{"keepDays": body.KeepDays}})
			if recorded != nil {
				log.Printf("[backend] rasto: %v", recorded)
			}
		}
		reply(w, map[string]int{"keepDays": body.KeepDays}, err)
	}))
}

func reply(w http.ResponseWriter, value any, err error) {
	if err != nil {
		log.Printf("[backend] rasto: %v", err)
		http.Error(w, "nao foi possivel tratar o rasto", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
