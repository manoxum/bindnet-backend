package backup

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"time"

	"bindnet/backend/internal/backup/archive"
	"bindnet/backend/internal/backup/targets"
)

// RemoteCopy e uma copia deste Bindnet guardada na aplicacao integrada.
type RemoteCopy struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	SizeBytes int64     `json:"sizeBytes"`
	CreatedAt time.Time `json:"createdAt"`
}

// RemoteCopies le essas copias. O restauro comeca sempre aqui, com a sessao e a
// confirmacao da pessoa: a aplicacao nao consegue restaurar o Bindnet.
type RemoteCopies interface {
	List(ctx context.Context) ([]RemoteCopy, error)
	Read(ctx context.Context, id string) ([]byte, error)
}

func registerRestoreRoutes(mux *http.ServeMux, session guard, svc *Service, record recorder) {
	mux.HandleFunc("POST /api/backup/restore", session(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, targets.MaxBytes))
		if err != nil {
			http.Error(w, "ficheiro demasiado grande ou incompleto", http.StatusBadRequest)
			return
		}
		restoreHandler(w, r, svc, data, record)
	}))
	mux.HandleFunc("GET /api/backup/remote", session(func(w http.ResponseWriter, r *http.Request) {
		if svc.remote == nil {
			respond(w, []RemoteCopy{}, nil)
			return
		}
		list, err := svc.remote.List(r.Context())
		respondStatus(w, list, err, http.StatusBadGateway)
	}))
	mux.HandleFunc("POST /api/backup/remote/{id}/restore", session(func(w http.ResponseWriter, r *http.Request) {
		if svc.remote == nil {
			http.Error(w, "nenhuma aplicação guarda as cópias", http.StatusNotFound)
			return
		}
		data, err := svc.remote.Read(r.Context(), r.PathValue("id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		restoreHandler(w, r, svc, data, record)
	}))
}

// confirmWord tem de vir no cabecalho X-Backup-Confirm para restaurar:
// evita um restauro acidental por um pedido mal formado.
const confirmWord = "RESTAURAR"

func restoreHandler(w http.ResponseWriter, r *http.Request, svc *Service, data []byte, record recorder) {
	if r.Header.Get("X-Backup-Confirm") != confirmWord {
		http.Error(w, "confirmacao em falta", http.StatusBadRequest)
		return
	}
	// O browser so envia cabecalhos em Latin-1: a frase-passe vem
	// percent-encoded (encodeURIComponent) para aceitar acentos.
	passphrase, err := url.PathUnescape(r.Header.Get("X-Backup-Passphrase"))
	if err != nil {
		http.Error(w, "frase-passe mal codificada", http.StatusBadRequest)
		return
	}
	snap, err := archive.Open(passphrase, data)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	safety, err := svc.RestoreWithSafetyCopy(r.Context(), snap, passphrase)
	record(r, "backup_restored", map[string]any{"from": snap.CreatedAt, "schema": snap.Schema, "safetyCopy": safety, "ok": err == nil})
	respondStatus(w, map[string]string{"safetyCopy": safety}, err, http.StatusBadRequest)
}
