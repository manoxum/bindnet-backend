package tracecapture

import (
	"mime"
	"net/http"
	"strings"

	"bindnet/backend/internal/trace"
)

// downloads: os GET que levam dados para fora; os outros sao so consulta.
var downloads = map[string]bool{}

func init() {
	for _, path := range []string{"files/item/{id}/download", "files/inbox/{id}/content", "files/s/{token}", "files/pub/s/{token}",
		"files/r/{token}", "files/r/{token}/{name...}", "files/pub/r/{token}", "files/pub/r/{token}/{name...}",
		"files/box/{id}", "files/pub/box/{id}", "backup/local/{id}/download", "certificates/{id}/download",
		"mesh/ca", "mesh/ca.mobileconfig", "mesh/mobile-app", "mesh/pairing/{id}/files/shared/{fileId}",
		"mesh/pairing/{id}/files/nodes/{node}/shared/{fileId}", "mesh/pairing/{id}/vpn/grant", "hotspot/logs", "dns/logs"} {
		downloads["GET /api/"+path] = true
	}
}

// silent sao sinais de vida dos programas deste computador (de 5 em 5 ou de 10 em
// 10 s: enchiam o rasto), ou pedidos ja registados.
var silent = map[string]bool{"POST /api/trace/transfers": true, "PUT /api/remote-control/agent/status": true,
	"PUT /api/folders/agent/status": true, "PUT /api/projects/computer": true}

const inbox = "PUT /api/mesh/pairing/{id}/files/inbox"

// object e o caminho pedido; o que e em si uma chave de acesso nunca se guarda.
func object(pattern string, r *http.Request) string {
	for _, secret := range []string{"{token}", "{ticket}", "{code}", "/box/{id}"} {
		if strings.Contains(pattern, secret) {
			_, path, _ := strings.Cut(pattern, " ")
			return path
		}
	}
	return r.URL.Path
}

// fileName e o nome do ficheiro que passou, quando o pedido ou a resposta o dizem.
func fileName(pattern string, r *http.Request, answer http.Header) string {
	if _, params, err := mime.ParseMediaType(answer.Get("Content-Disposition")); err == nil && params["filename"] != "" {
		return params["filename"]
	}
	if pattern == inbox || pattern == "POST /api/files/peers/{pid}/upload" {
		return r.URL.Query().Get("name")
	}
	return ""
}

// classify decide se um pedido terminado vai para o rasto e como. collapse: e
// coisa que se repete sozinha e junta-se (ver repeats).
func classify(pattern string, r *http.Request, status int) (e trace.Event, collapse, keep bool) {
	refused := status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusTooManyRequests
	e = trace.Event{Direction: trace.In, Result: "ok"}
	switch {
	case status >= 400 && refused:
		e.Result = "refused"
	case status >= 400:
		e.Result = "failed"
	}
	read := r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
	switch {
	case silent[pattern] && !refused:
		return e, false, false
	case refused:
		e.Action, collapse = "refused", true
	case pattern == "" && (status >= 400 || r.Method == http.MethodHead || r.Method == http.MethodOptions):
		return e, false, false
	case pattern == "":
		// Sem rota e com resposta: passou para outro no (repartilha, internet direta).
		e.Action, collapse = "relayed", true
	case read && downloads[pattern]:
		e.Action, e.Direction, collapse = "downloaded", trace.Out, true
	case read:
		return e, false, false
	case r.Method == http.MethodPost && strings.HasSuffix(pattern, "/{token}") && downloads["GET "+strings.TrimPrefix(pattern, "POST ")]:
		// Num link, escrever a senha certa nao e nada que passe; levar os escolhidos num .zip e uma descarga.
		if r.URL.Query().Get("unlock") != "" {
			return e, false, false
		}
		e.Action, e.Direction, collapse = "downloaded", trace.Out, true
	case pattern == inbox:
		e.Action = "received"
	default:
		e.Action = map[string]string{"POST": "posted", "PUT": "updated", "PATCH": "updated", "DELETE": "deleted"}[r.Method]
		if e.Action == "" {
			return e, false, false
		}
		// Os outros nos repetem avisos e sondagens.
		// e uma falha que um programa insiste em repetir junta-se.
		collapse = status >= 400 || strings.Contains(pattern, "/api/mesh/pairing/{id}/")
	}
	e.Object = object(pattern, r)
	return e, collapse, true
}
