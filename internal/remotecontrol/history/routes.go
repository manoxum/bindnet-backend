package history

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
)

// Page e o que os paineis mostram.
type Page struct {
	// Live sao as sessoes em curso ou em pausa; Sessions as terminadas.
	Live     []Session `json:"live"`
	Sessions []Session `json:"sessions"`
	KeepDays int       `json:"keepDays"`
}

// List le o historico, com o que esta em curso a parte.
func (l *Ledger) List(ctx context.Context, now time.Time) (Page, error) {
	page := Page{Live: []Session{}, Sessions: []Session{}, KeepDays: KeepDays}
	if err := l.Flush(ctx, now); err != nil {
		return page, err
	}
	found, err := l.query(ctx, `true ORDER BY (ended_at IS NULL) DESC, started_at DESC LIMIT $1`, listed)
	if err != nil {
		return page, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range found {
		if current := l.open[slot{s.Pairing, s.Kind, s.Direction}]; current != nil && current.ID == s.ID {
			s.idle, s.LastSeen = current.idle, current.LastSeen
		}
		s.State = s.state(now)
		if s.State == StateEnded {
			page.Sessions = append(page.Sessions, s)
		} else {
			page.Live = append(page.Live, s)
		}
	}
	// As que estao mesmo em uso primeiro.
	slices.SortStableFunc(page.Live, func(a, b Session) int {
		return map[string]int{StateLive: 0, StatePaused: 1}[a.State] - map[string]int{StateLive: 0, StatePaused: 1}[b.State]
	})
	return page, nil
}

// Clear apaga as terminadas; a que estiver em curso continua a ser registada.
func (l *Ledger) Clear(ctx context.Context) (int64, error) {
	if err := l.Flush(ctx, time.Now()); err != nil {
		return 0, err
	}
	result, err := l.db.ExecContext(ctx, `DELETE FROM mesh_session_history WHERE ended_at IS NOT NULL`)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// RegisterRoutes: so com a sessao do painel. Nunca ha rota para outros nos.
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, l *Ledger, aud *audit.Client) {
	const path = "/api/remote-control/history"
	mux.HandleFunc("GET "+path, auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		page, err := l.List(r.Context(), time.Now())
		reply(w, page, err)
	}))
	mux.HandleFunc("DELETE "+path, auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		cleared, err := l.Clear(r.Context())
		if err == nil {
			// Limpar deixa rasto: senao servia para esconder um acesso.
			user, _ := auth.SessionUser(r, admin)
			aud.Record(r.Context(), "remote_history_cleared", user, map[string]any{"section": "remote-control", "sessions": cleared})
		}
		reply(w, map[string]int64{"cleared": cleared}, err)
	}))
}

func reply(w http.ResponseWriter, value any, err error) {
	if err != nil {
		http.Error(w, "não foi possível ler o histórico de sessões", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(value)
}
