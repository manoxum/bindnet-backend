package devices

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/hotspot/connected"
	"bindnet/backend/internal/hotspot/store/settings"
	"bindnet/backend/internal/workerapi"
)

const (
	wiredRefusal = "Por cabo não é possível desligar um aparelho: a ligação é do router. Para o impedir de usar a internet, corte-a."
	noDisconnect = "Neste computador não é possível desligar um aparelho da rede sem o bloquear."
)

// disconnector junta o que a rota precisa, para os ensaios o poderem fingir.
type disconnector struct {
	config func(context.Context) (map[string]string, error)
	worker func(context.Context, string, string, any, any) error
	record func(r *http.Request, mac string)
}

// RegisterDisconnectRoute: derruba um aparelho do Wi-Fi sem mexer na lista de bloqueados.
func RegisterDisconnectRoute(mux *http.ServeMux, admin *auth.Administrator, db *sql.DB, worker *workerapi.Client, log *audit.Client) {
	d := disconnector{
		config: func(ctx context.Context) (map[string]string, error) { return settings.Get(ctx, db) },
		worker: worker.Call,
		record: func(r *http.Request, mac string) {
			username, _ := auth.SessionUser(r, admin)
			log.Record(r.Context(), "device_disconnected", username, map[string]any{"mac": mac})
		},
	}
	mux.HandleFunc("POST /api/hotspot/clients/{mac}/disconnect", auth.RequireSession(admin, d.serve))
}

func (d disconnector) serve(w http.ResponseWriter, r *http.Request) {
	mac, err := connected.NormalizeMAC(r.PathValue("mac"))
	if err != nil {
		http.Error(w, "mac invalido", http.StatusBadRequest)
		return
	}
	config, err := d.config(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if settings.Wired(config) {
		http.Error(w, wiredRefusal, http.StatusConflict)
		return
	}
	body := map[string]string{"interface": settings.ClientInterface(config), "mac": mac}
	if err := d.worker(r.Context(), http.MethodPost, "/hotspot/disconnect", body, nil); err != nil {
		// Um worker sem a funcao (Windows sem Docker, ou antigo) recusa; nunca se troca por um bloqueio.
		var refused *workerapi.StatusError
		if errors.As(err, &refused) && (refused.Status == http.StatusNotImplemented || refused.Status == http.StatusNotFound) {
			http.Error(w, noDisconnect, http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	d.record(r, mac)
	w.WriteHeader(http.StatusNoContent)
}
