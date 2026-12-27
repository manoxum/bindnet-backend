package profiles

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/hotspot/connected"
	"bindnet/backend/internal/hotspot/store/profilestore"
	"bindnet/backend/internal/hotspot/store/subscriptionstore"
	"bindnet/backend/internal/workerapi"
)

type hotspotDeviceProfileRequest struct {
	ProfileID string `json:"profileId"`
}

// registerDeviceProfileRoute atribui um perfil a um dispositivo.
func registerDeviceProfileRoute(mux *http.ServeMux, admin *auth.Administrator, db *sql.DB, worker *workerapi.Client, audit *audit.Client) {
	mux.HandleFunc("PATCH /api/hotspot/devices/{mac}/profile", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		mac, err := connected.NormalizeMAC(r.PathValue("mac"))
		if err != nil {
			http.Error(w, "mac invalido", http.StatusBadRequest)
			return
		}
		var req hotspotDeviceProfileRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.ProfileID == "" {
			http.Error(w, "campo 'profileId' obrigatorio", http.StatusBadRequest)
			return
		}
		if _, found, err := profilestore.GetProfile(db, req.ProfileID); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		} else if !found {
			http.Error(w, "perfil nao encontrado", http.StatusBadRequest)
			return
		}
		cancelled, err := subscriptionstore.Assign(db, mac, req.ProfileID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		ApplyDeviceLive(r.Context(), db, worker, mac)
		username, _ := auth.SessionUser(r, admin)
		audit.Record(r.Context(), "device_profile_assigned", username, map[string]any{"mac": mac, "profileId": req.ProfileID})
		if cancelled != nil {
			audit.Record(r.Context(), "subscription_cancelled", username, subscriptionstore.AuditDetails(*cancelled, cancelled.ExpiresAt))
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}

// registerDeviceSubscriptionRoute diz por que voucher e ate quando o
// dispositivo tem o perfil; null = nao tem subscricao.
func registerDeviceSubscriptionRoute(mux *http.ServeMux, admin *auth.Administrator, db *sql.DB) {
	mux.HandleFunc("GET /api/hotspot/devices/{mac}/subscription", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		mac, err := connected.NormalizeMAC(r.PathValue("mac"))
		if err != nil {
			http.Error(w, "mac invalido", http.StatusBadRequest)
			return
		}
		subscription, err := subscriptionstore.Active(db, mac)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(subscription)
	}))
}
