// Package vouchers emite, lista, revoga e resgata vouchers de credito.
//
// vouchers/routes.go gerencia vouchers (cartoes de recarga) do
// hotspot - emitidos em lote pelo admin,
// resgatados uma unica vez pelo proprio dispositivo sem login (ver
// portal/routes.go e vouchers/redemption). Cada voucher leva a um perfil, por
// um prazo opcional; os antigos so somam credito. A criacao/listagem
// dos lotes (hotspot_voucher_batches) fica em vouchers/batches.go.
package vouchers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/hotspot/store/voucherstore"
)

func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, db *sql.DB, audit *audit.Client) {
	registerBatchRoutes(mux, admin, db, audit)

	mux.HandleFunc("GET /api/hotspot/vouchers", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		vouchers, err := listVouchers(db, r.URL.Query().Get("status"), r.URL.Query().Get("batchId"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(vouchers)
	}))

	mux.HandleFunc("DELETE /api/hotspot/vouchers/{code}", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		code := r.PathValue("code")
		revoked, err := revokeVoucher(db, code)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !revoked {
			http.Error(w, "voucher inexistente ou ja usado/revogado", http.StatusConflict)
			return
		}
		username, _ := auth.SessionUser(r, admin)
		audit.Record(r.Context(), "voucher_revoked", username, map[string]any{"code": code})
		w.WriteHeader(http.StatusNoContent)
	}))
}

func listVouchers(db *sql.DB, status, batchID string) ([]voucherstore.Voucher, error) {
	query := `
		SELECT v.code, COALESCE(v.batch_id, ''), ` + voucherstore.StatusSQL + `, COALESCE(v.note, ''), COALESCE(v.redeemed_by_mac, ''),
		       v.redeemed_at, v.created_at, ` + voucherstore.TermsColumns + `
		FROM hotspot_vouchers v
		LEFT JOIN hotspot_profiles p ON p.id = v.profile_id
	`
	conditions := []string{}
	args := []any{}
	if status != "" {
		args = append(args, status)
		conditions = append(conditions, fmt.Sprintf("%s = $%d", voucherstore.StatusSQL, len(args)))
	}
	if batchID != "" {
		args = append(args, batchID)
		conditions = append(conditions, fmt.Sprintf("v.batch_id = $%d", len(args)))
	}
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += ` ORDER BY v.created_at DESC`

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	vouchers := []voucherstore.Voucher{}
	for rows.Next() {
		var v voucherstore.Voucher
		if err := rows.Scan(append([]any{&v.Code, &v.BatchID, &v.Status, &v.Note, &v.RedeemedByMAC, &v.RedeemedAt, &v.CreatedAt},
			v.Terms.Dest()...)...); err != nil {
			return nil, err
		}
		vouchers = append(vouchers, v)
	}
	return vouchers, rows.Err()
}

func revokeVoucher(db *sql.DB, code string) (bool, error) {
	result, err := db.Exec(`UPDATE hotspot_vouchers SET status = 'revoked' WHERE code = $1 AND status = 'active'`, code)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}
