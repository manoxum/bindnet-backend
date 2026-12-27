package vouchers

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/hotspot/store/voucherstore"
)

type hotspotVoucherIssueResponse struct {
	Batch    hotspotVoucherBatch    `json:"batch"`
	Vouchers []voucherstore.Voucher `json:"vouchers"`
}

func registerBatchRoutes(mux *http.ServeMux, admin *auth.Administrator, db *sql.DB, audit *audit.Client) {
	mux.HandleFunc("GET /api/hotspot/voucher-batches", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		batches, err := listVoucherBatches(db)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(batches)
	}))

	mux.HandleFunc("GET /api/hotspot/voucher-batches/{id}", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		batch, err := getVoucherBatch(db, r.PathValue("id"))
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				http.Error(w, "lote nao encontrado", http.StatusNotFound)
				return
			}
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(batch)
	}))

	mux.HandleFunc("POST /api/hotspot/vouchers", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var req hotspotVoucherIssueRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "corpo invalido", http.StatusBadRequest)
			return
		}
		batch, vouchers, err := issueVoucherBatch(db, req)
		if errors.Is(err, errIssue) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		username, _ := auth.SessionUser(r, admin)
		audit.Record(r.Context(), "voucher_issued", username, map[string]any{
			"batchId": batch.ID, "quantity": batch.Quantity, "amountBytes": batch.AmountBytes, "profileId": batch.ProfileID,
		})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(hotspotVoucherIssueResponse{Batch: batch, Vouchers: vouchers})
	}))
}
