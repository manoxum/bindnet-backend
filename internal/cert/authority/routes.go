package authority

import (
	"encoding/json"
	"net/http"
	"runtime"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/workerapi"
)

type installLocalCARequest struct {
	CertificatePEM string `json:"certificatePem,omitempty"`
}

type installLocalCAWorkerRequest struct {
	CertificatePEM string `json:"certificatePem"`
}

type browserTrustResult struct {
	Store     string `json:"store"`
	Path      string `json:"path"`
	Installed bool   `json:"installed"`
	Error     string `json:"error,omitempty"`
}

type installLocalCAResponse struct {
	Path          string               `json:"path,omitempty"`
	Output        string               `json:"output,omitempty"`
	BrowserStores []browserTrustResult `json:"browserStores,omitempty"`
	// OpenURL: no Windows o painel abre-o e a pessoa confirma no programa.
	OpenURL string `json:"openUrl,omitempty"`
}

func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, ca *LocalCA, worker *workerapi.Client, auditClient *audit.Client, known KnownCA) {
	mux.HandleFunc("GET /api/certificates/ca", auth.RequireSession(admin, func(w http.ResponseWriter, _ *http.Request) {
		ServeCertificate(w, ca.CertificatePEM, "bindnet-local-ca.crt")
	}))
	RegisterPublic(mux, ca.CertificatePEM)
	mux.HandleFunc("GET /api/mesh/ca.mobileconfig", func(w http.ResponseWriter, _ *http.Request) {
		serveMobileconfig(w, ca.CertificatePEM, ca.Cert.Subject.CommonName)
	})
	mux.HandleFunc("POST /api/certificates/ca/install-local", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		username, _ := auth.SessionUser(r, admin)
		var req installLocalCARequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		certificatePEM := ca.CertificatePEM
		if req.CertificatePEM != "" {
			certificatePEM = req.CertificatePEM
		}
		if runtime.GOOS == "windows" {
			link, status, err := trustLink(r.Context(), certificatePEM, known)
			if err != nil {
				http.Error(w, err.Error(), status)
				return
			}
			auditClient.Record(r.Context(), "ca_trust_requested", username, map[string]any{"link": link})
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(installLocalCAResponse{OpenURL: link})
			return
		}
		var response installLocalCAResponse
		if err := worker.Call(r.Context(), http.MethodPost, "/ca/install-local", installLocalCAWorkerRequest{CertificatePEM: certificatePEM}, &response); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		auditClient.Record(r.Context(), "ca_installed_local", username, map[string]any{"path": response.Path})
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
}

// RegisterPublic entrega a CA sem sessao: e a parte publica, que cada aparelho
// precisa de instalar (tambem durante o primeiro arranque).
func RegisterPublic(mux *http.ServeMux, certificatePEM string) {
	mux.HandleFunc("GET /api/mesh/ca", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		ServeCertificate(w, certificatePEM, "bindnet-local-ca.crt")
	})
}

func ServeCertificate(w http.ResponseWriter, pemContent, filename string) {
	w.Header().Set("Content-Type", "application/x-x509-ca-cert")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	_, _ = w.Write([]byte(pemContent))
}
