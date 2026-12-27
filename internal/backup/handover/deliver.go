package handover

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

// result e o que a aplicacao comunica depois de guardar (ou nao) a copia.
type result struct {
	Status       string     `json:"status"`
	SHA256       string     `json:"sha256"`
	Destinations int        `json:"destinations"`
	NextRunAt    *time.Time `json:"nextRunAt"`
}

var (
	handoverID = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	sha256Hex  = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func (r result) valid() bool {
	return (r.Status == "failed" || (r.Status == "stored" && r.Destinations > 0 && sha256Hex.MatchString(r.SHA256))) &&
		r.Destinations >= 0 && r.Destinations <= 1000
}

// RegisterIntegrationRoutes expoe a capacidade `backup` da API de integracao.
func (s *Service) RegisterIntegrationRoutes(mux *http.ServeMux, token TokenCheck, record Recorder) {
	// authorize exige o token e a permissao de copia, que e separada da de
	// certificados e sites.
	authorize := func(w http.ResponseWriter, r *http.Request) (string, bool) {
		tokenID, ok := token(w, r, s.db)
		if !ok {
			return "", false
		}
		allowed, err := s.allowed(r.Context(), tokenID)
		if err != nil {
			http.Error(w, "falha ao verificar a permissão", http.StatusInternalServerError)
			return "", false
		}
		if !allowed {
			http.Error(w, "este token não tem permissão para cópias de segurança", http.StatusForbidden)
			return "", false
		}
		return tokenID, true
	}
	mux.HandleFunc("POST /api/integrations/v1/backup", func(w http.ResponseWriter, r *http.Request) {
		if tokenID, ok := authorize(w, r); ok {
			s.deliver(w, r, tokenID, record)
		}
	})
	mux.HandleFunc("POST /api/integrations/v1/backup/{id}/result", func(w http.ResponseWriter, r *http.Request) {
		tokenID, ok := authorize(w, r)
		if !ok {
			return
		}
		var req result
		id := r.PathValue("id")
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil || !req.valid() || !handoverID.MatchString(id) {
			http.Error(w, "pedido inválido", http.StatusBadRequest)
			return
		}
		saved, err := s.finish(r.Context(), tokenID, id, req)
		if err != nil {
			http.Error(w, "falha ao gravar o resultado", http.StatusInternalServerError)
			return
		}
		if !saved {
			http.Error(w, "cópia desconhecida, já comunicada ou com outra soma", http.StatusConflict)
			return
		}
		record(r.Context(), "backup_handover_"+req.Status, "integration:"+tokenID, map[string]any{"copy": id, "destinations": req.Destinations})
		w.WriteHeader(http.StatusNoContent)
	})
}

func retryLater(w http.ResponseWriter, status int, seconds int, message string) {
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	http.Error(w, message, status)
}

func (s *Service) deliver(w http.ResponseWriter, r *http.Request, tokenID string, record Recorder) {
	ctx := r.Context()
	recent, err := s.recentCount(ctx, tokenID)
	if err != nil {
		http.Error(w, "falha ao preparar a cópia", http.StatusInternalServerError)
		return
	}
	if recent >= maxPerHour {
		retryLater(w, http.StatusTooManyRequests, 3600, "demasiadas cópias na última hora")
		return
	}
	if err := s.EnsurePassphrase(ctx); err != nil {
		http.Error(w, "falha ao preparar a frase-passe", http.StatusInternalServerError)
		return
	}
	name, data, err := s.build(ctx)
	if errors.Is(err, ErrBusy) {
		retryLater(w, http.StatusConflict, 30, err.Error())
		return
	}
	if err != nil {
		// O erro pode citar o banco: fica no registo do servidor, nao na resposta.
		log.Printf("[backend] copias: falha ao criar a copia para a integracao: %v", err)
		http.Error(w, "falha ao criar a cópia", http.StatusInternalServerError)
		return
	}
	digest := sha256.Sum256(data)
	sum := hex.EncodeToString(digest[:])
	id, err := s.insert(context.WithoutCancel(ctx), tokenID, sum, len(data))
	if err != nil {
		http.Error(w, "falha ao registar a cópia", http.StatusInternalServerError)
		return
	}
	record(ctx, "backup_handover_delivered", "integration:"+tokenID, map[string]any{"copy": id, "bytes": len(data), "sha256": sum})
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Backup-Id", id)
	w.Header().Set("X-Backup-Sha256", sum)
	_, _ = w.Write(data)
}
