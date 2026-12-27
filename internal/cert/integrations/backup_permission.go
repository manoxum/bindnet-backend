package integrations

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
)

// registerBackupPermissionRoute da ou tira a um token a permissao de pedir
// copias de seguranca. Um token antigo so a ganha por aqui, com a sessao do dono.
func registerBackupPermissionRoute(mux *http.ServeMux, admin *auth.Administrator, db *sql.DB, aud *audit.Client) {
	mux.HandleFunc("PUT /api/integrations/tokens/{id}/backup", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Allowed bool `json:"allowed"`
		}
		id := r.PathValue("id")
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil || len(id) != 36 {
			http.Error(w, "pedido inválido", http.StatusBadRequest)
			return
		}
		// Repetir o pedido nao muda a data da permissao, de onde se conta o prazo.
		result, err := db.ExecContext(r.Context(), `UPDATE integration_tokens SET backup_allowed_at = CASE WHEN $1 THEN COALESCE(backup_allowed_at, $2) END
WHERE id = $3 AND revoked_at IS NULL`, req.Allowed, backupAllowedAt(true), id)
		if err != nil {
			http.Error(w, "falha ao mudar a permissão", http.StatusInternalServerError)
			return
		}
		if count, _ := result.RowsAffected(); count == 0 {
			http.Error(w, "token não encontrado ou revogado", http.StatusNotFound)
			return
		}
		user, _ := auth.SessionUser(r, admin)
		aud.Record(r.Context(), "integration_token_backup_changed", user, map[string]any{"id": id, "allowed": req.Allowed})
		w.WriteHeader(http.StatusNoContent)
	}))
}

// permissions sao as do token, para a aplicacao saber o que pode pedir.
func permissions(r *http.Request, db *sql.DB, tokenID string) ([]string, error) {
	list := []string{"certificates", "sites"}
	var backup bool
	if err := db.QueryRowContext(r.Context(), `SELECT backup_allowed_at IS NOT NULL FROM integration_tokens WHERE id = $1`, tokenID).Scan(&backup); err != nil {
		return nil, err
	}
	if backup {
		list = append(list, "backup")
	}
	return list, nil
}
