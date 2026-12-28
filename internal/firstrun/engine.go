package firstrun

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"bindnet/backend/internal/workerapi"
)

// safeEngine e a primeira versao do Docker que impede a rede local de chegar, por rota
// direta, a uma porta publicada so em 127.0.0.1.
const safeEngine = 28

// oldEngine recusa o assistente num Docker mais antigo. Sem resposta, tambem recusa.
func oldEngine(ctx context.Context, worker *workerapi.Client) string {
	var engine struct {
		Version string `json:"version"`
	}
	if err := worker.Call(ctx, http.MethodGet, "/edge/engine", nil, &engine); err != nil {
		return "o serviço do computador ainda não respondeu; tente de novo dentro de instantes"
	}
	if engine.Version == "" { // sem Docker
		return ""
	}
	major, _, _ := strings.Cut(engine.Version, ".")
	if number, err := strconv.Atoi(major); err != nil || number < safeEngine {
		return "o assistente precisa do Docker 28 ou mais recente (há o " + engine.Version +
			"); atualize-o ou defina ADMIN_USERNAME e ADMIN_PASSWORD no ambiente"
	}
	return ""
}
