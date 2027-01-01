package devices

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/workerapi"
)

// askDisconnect usa um worker a fingir: nenhum ensaio toca num hotspot verdadeiro.
func askDisconnect(mac, link string, refusal error) (int, string, []string) {
	var done []string
	d := disconnector{
		config: func(context.Context) (map[string]string, error) {
			return map[string]string{"HOTSPOT_LINK": link, "WIFI_INTERFACE": "wlan0"}, nil
		},
		worker: func(_ context.Context, method, path string, body, _ any) error {
			sent := body.(map[string]string)
			done = append(done, method+" "+path+" "+sent["interface"]+" "+sent["mac"])
			return refusal
		},
		record: func(_ *http.Request, mac string) { done = append(done, "audit "+mac) },
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/hotspot/clients/{mac}/disconnect", d.serve)
	answer := httptest.NewRecorder()
	mux.ServeHTTP(answer, httptest.NewRequest(http.MethodPost, "/api/hotspot/clients/"+mac+"/disconnect", nil))
	return answer.Code, strings.TrimSpace(answer.Body.String()), done
}

func TestDisconnectNeedsSession(t *testing.T) {
	mux := http.NewServeMux()
	RegisterDisconnectRoute(mux, &auth.Administrator{Username: "admin", SecretHex: "00"}, nil, workerapi.New("/nao-existe"), nil)
	answer := httptest.NewRecorder()
	mux.ServeHTTP(answer, httptest.NewRequest(http.MethodPost, "/api/hotspot/clients/02:00:00:00:00:01/disconnect", nil))
	if answer.Code != http.StatusUnauthorized {
		t.Fatal(answer.Code)
	}
}

func TestDisconnect(t *testing.T) {
	code, _, done := askDisconnect("02:00:00:00:00:0A", "wifi", nil)
	want := []string{"POST /hotspot/disconnect wlan0 02:00:00:00:00:0a", "audit 02:00:00:00:00:0a"}
	if code != http.StatusNoContent || !slices.Equal(done, want) {
		t.Fatal(code, done)
	}
}

func TestDisconnectRefusals(t *testing.T) {
	if code, _, done := askDisconnect("nada", "wifi", nil); code != http.StatusBadRequest || done != nil {
		t.Fatal(code, done)
	}
	if code, said, done := askDisconnect("02:00:00:00:00:01", "wired", nil); code != http.StatusConflict || said != wiredRefusal || done != nil {
		t.Fatal(code, said, done)
	}
	// Sem a funcao no worker: mensagem clara, um so pedido e nada na auditoria.
	for _, status := range []int{http.StatusNotImplemented, http.StatusNotFound} {
		code, said, done := askDisconnect("02:00:00:00:00:01", "wifi", &workerapi.StatusError{Status: status})
		if code != http.StatusConflict || said != noDisconnect || len(done) != 1 {
			t.Fatal(code, said, done)
		}
	}
	if code, _, done := askDisconnect("02:00:00:00:00:01", "wifi", &workerapi.StatusError{Status: 502}); code != http.StatusBadGateway || len(done) != 1 {
		t.Fatal(code, done)
	}
}
