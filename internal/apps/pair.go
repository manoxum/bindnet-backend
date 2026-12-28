package apps

import (
	basedomain "bindnet/backend/internal/platform/domain"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"bindnet/backend/internal/apps/copies"
)

// pairResponse e a resposta da aplicacao. Uma versao antiga so diz que ficou
// emparelhada: o resto fica vazio e nada muda.
type pairResponse struct {
	Backup struct {
		// State diz se a regra de copia ficou criada, ou o que falta.
		State string `json:"state"`
		// Key deixa o Bindnet listar e descarregar as suas copias.
		Key string `json:"key"`
	} `json:"backup"`
}

var backupState = regexp.MustCompile(`^[a-z_]{1,40}$`)

// parsePairResponse aceita so valores com o formato combinado. A resposta vem de
// outro programa e vai para o painel e para um cabecalho HTTP.
func parsePairResponse(raw []byte, backup bool) pairResponse {
	var parsed pairResponse
	if !backup || json.Unmarshal(raw, &parsed) != nil {
		return pairResponse{}
	}
	if !copies.KeyFormat.MatchString(parsed.Backup.Key) {
		parsed.Backup.Key = ""
	}
	if !backupState.MatchString(parsed.Backup.State) {
		parsed.Backup.State = ""
	}
	return parsed
}

// pair entrega o token a aplicacao pelo dominio novo (valida o site
// inteiro: DNS do nginx, certificado da CA e proxy ate ao container).
func (s *Service) pair(ctx context.Context, domain, path, token string, backup bool) (pairResponse, error) {
	permissions := []string{"certificates", "sites"}
	if backup {
		permissions = append(permissions, "backup")
	}
	body, _ := json.Marshal(map[string]any{"url": basedomain.AdminURL(), "token": token, "caPem": s.caPEM, "domain": domain, "permissions": permissions})
	var lastErr error
	// O nginx acabou de recarregar e a aplicacao pode ainda estar a subir.
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return pairResponse{}, ctx.Err()
			case <-time.After(time.Duration(attempt) * 2 * time.Second):
			}
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+domain+path, bytes.NewReader(body))
		if err != nil {
			return pairResponse{}, err
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := s.client.Do(request)
		if err != nil {
			lastErr = err
			continue
		}
		message, _ := io.ReadAll(io.LimitReader(response.Body, 8192))
		response.Body.Close()
		if response.StatusCode < 300 {
			return parsePairResponse(message, backup), nil
		}
		lastErr = fmt.Errorf("%s respondeu %d: %s", domain, response.StatusCode, strings.TrimSpace(string(message)))
		if response.StatusCode < 500 && response.StatusCode != http.StatusTooManyRequests {
			return pairResponse{}, lastErr
		}
	}
	return pairResponse{}, lastErr
}
