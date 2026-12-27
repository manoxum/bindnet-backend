package handover

import (
	"encoding/json"
	"errors"
	"net/http"

	"bindnet/backend/internal/backup/settings"
)

// RegisterPanelRoutes: quem faz as copias e a guarda da frase-passe gerada. So
// com sessao do painel.
func (s *Service) RegisterPanelRoutes(mux *http.ServeMux, session func(http.HandlerFunc) http.HandlerFunc, record func(r *http.Request, action string, details map[string]any)) {
	mux.HandleFunc("GET /api/backup/handover", session(func(w http.ResponseWriter, r *http.Request) {
		status, err := s.Status(r.Context())
		if err == nil && status.Allowed {
			err = s.EnsurePassphrase(r.Context())
		}
		if err != nil {
			http.Error(w, "falha ao ver quem faz as cópias", http.StatusInternalServerError)
			return
		}
		cfg, err := settings.Load(r.Context(), s.db)
		if err != nil {
			http.Error(w, "falha ao ler a configuração das cópias", http.StatusInternalServerError)
			return
		}
		status.PassphrasePending = cfg.PassphrasePending
		respond(w, status)
	}))
	// POST, e nao GET: mostrar um segredo fica na auditoria e nunca em cache.
	mux.HandleFunc("POST /api/backup/passphrase/reveal", session(func(w http.ResponseWriter, r *http.Request) {
		passphrase, err := settings.PendingPassphrase(r.Context(), s.db)
		if err != nil {
			passphraseError(w, err)
			return
		}
		record(r, "backup_passphrase_revealed", nil)
		respond(w, map[string]string{"passphrase": passphrase})
	}))
	mux.HandleFunc("POST /api/backup/passphrase/confirm", session(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			LastGroup string `json:"lastGroup"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil {
			http.Error(w, "pedido inválido", http.StatusBadRequest)
			return
		}
		if err := settings.ConfirmPassphrase(r.Context(), s.db, req.LastGroup); err != nil {
			passphraseError(w, err)
			return
		}
		record(r, "backup_passphrase_confirmed", nil)
		w.WriteHeader(http.StatusNoContent)
	}))
}

func passphraseError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, settings.ErrNothingPending):
		http.Error(w, "Não há nenhuma frase-passe por confirmar.", http.StatusConflict)
	case errors.Is(err, settings.ErrWrongGroup):
		http.Error(w, "O último grupo não corresponde. Confira a frase-passe que guardou.", http.StatusBadRequest)
	default:
		http.Error(w, "falha ao ler a frase-passe", http.StatusInternalServerError)
	}
}

func respond(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(value)
}
