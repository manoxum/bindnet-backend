package push

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/notify/push/webpush"
)

const maxBody = 8 << 10

type auditRecorder interface {
	Record(context.Context, string, string, map[string]any)
}

// device e uma inscricao vista pelo painel. O endereco e as chaves nao saem:
// quem os tiver pode enviar avisos a esse browser.
type device struct {
	ID        int64      `json:"id"`
	Label     string     `json:"label"`
	Kinds     []string   `json:"kinds"`
	Current   bool       `json:"current"`
	CreatedAt time.Time  `json:"createdAt"`
	LastOK    *time.Time `json:"lastOkAt,omitempty"`
	LastError string     `json:"lastError,omitempty"`
}

// request segue o PushSubscription.toJSON() do browser. Kinds em falta mantem
// as categorias que a sessao ja tinha.
type request struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	Kinds []string `json:"kinds"`
}

func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, s *Service, aud auditRecorder) {
	handle := func(pattern string, next func(w http.ResponseWriter, r *http.Request, ref string)) {
		mux.HandleFunc(pattern, auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
			ref, ok := auth.SessionRef(r, admin)
			if !ok {
				http.Error(w, "sessão antiga: recarregue o painel e tente de novo", http.StatusConflict)
				return
			}
			next(w, r, ref)
		}))
	}
	handle("GET /api/push", s.show)
	handle("PUT /api/push/subscription", func(w http.ResponseWriter, r *http.Request, ref string) {
		if !s.subscribe(w, r, ref) {
			return
		}
		username, _ := auth.SessionUser(r, admin)
		aud.Record(r.Context(), "push_subscribed", username, nil)
		w.WriteHeader(http.StatusNoContent)
	})
	handle("DELETE /api/push/subscriptions/{id}", func(w http.ResponseWriter, r *http.Request, _ string) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if _, err := s.db.ExecContext(r.Context(), `DELETE FROM push_subscriptions WHERE id = $1`, id); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		username, _ := auth.SessionUser(r, admin)
		aud.Record(r.Context(), "push_removed", username, nil)
		w.WriteHeader(http.StatusNoContent)
	})
	handle("POST /api/push/test", s.test)
}

func (s *Service) show(w http.ResponseWriter, r *http.Request, ref string) {
	_, err := s.db.ExecContext(r.Context(), `UPDATE push_subscriptions SET seen_at = CURRENT_TIMESTAMP WHERE session_ref = $1`, ref)
	var rows []row
	if err == nil {
		rows, err = list(r.Context(), s.db)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	devices := []device{}
	for _, item := range rows {
		d := device{ID: item.id, Label: item.label, Kinds: item.kinds, Current: item.sessionRef == ref, CreatedAt: item.createdAt, LastError: item.lastError}
		if item.lastOK.Valid {
			d.LastOK = &item.lastOK.Time
		}
		devices = append(devices, d)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"publicKey": s.client.PublicKey(), "devices": devices, "max": maxPerUser})
}

func (s *Service) subscribe(w http.ResponseWriter, r *http.Request, ref string) bool {
	var req request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&req); err != nil {
		http.Error(w, "pedido inválido", http.StatusBadRequest)
		return false
	}
	item := row{sessionRef: ref, label: browserLabel(r.UserAgent()), kinds: req.Kinds, sub: webpush.Subscription{Endpoint: req.Endpoint}}
	item.sub.P256dh, _ = base64.RawURLEncoding.DecodeString(req.Keys.P256dh)
	item.sub.Auth, _ = base64.RawURLEncoding.DecodeString(req.Keys.Auth)
	if err := item.sub.Check(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	for _, kind := range req.Kinds {
		if kinds[kind] == "" {
			http.Error(w, "categoria desconhecida", http.StatusBadRequest)
			return false
		}
	}
	slices.Sort(item.kinds)
	item.kinds = slices.Compact(item.kinds)
	username, _ := auth.SessionUser(r, s.admin)
	err := save(r.Context(), s.db, username, item)
	switch {
	case errors.Is(err, errLimit) || errors.Is(err, errUnknown):
		http.Error(w, err.Error(), http.StatusConflict)
	case err != nil:
		http.Error(w, "não foi possível guardar os avisos deste dispositivo", http.StatusInternalServerError)
	}
	return err == nil
}
