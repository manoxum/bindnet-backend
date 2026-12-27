package live_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/coder/websocket"

	"bindnet/backend/internal/pairing/meshssh/terminal/entry"
	"bindnet/backend/internal/pairing/meshssh/terminal/flow"
)

func TestOnlyThePanelOpensTerminals(t *testing.T) {
	a, _, _ := pair(t)
	page := a.login(t)
	dial := func(change func(http.Header)) int {
		header := page.headers()
		change(header)
		conn, response, err := websocket.Dial(context.Background(), a.panel.URL+"/api/mesh/terminal/ws", &websocket.DialOptions{HTTPClient: a.panel.Client(), HTTPHeader: header})
		if err == nil {
			conn.CloseNow()
			return http.StatusSwitchingProtocols
		}
		if response == nil {
			return 0
		}
		return response.StatusCode
	}
	if code := dial(func(h http.Header) { h.Del("Cookie") }); code != http.StatusUnauthorized {
		t.Errorf("sem sessao: %d", code)
	}
	if code := dial(func(h http.Header) { h.Set("Origin", "https://mau.com"); h.Set("Sec-Fetch-Site", "cross-site") }); code != http.StatusForbidden {
		t.Errorf("outro site: %d", code)
	}
	if code := dial(func(h http.Header) { h.Del("Origin") }); code != http.StatusForbidden {
		t.Errorf("sem origem: %d", code)
	}
	if code := dial(func(http.Header) {}); code != http.StatusSwitchingProtocols {
		t.Errorf("o painel: %d", code)
	}
}

func TestIdentityIsProvedEachTime(t *testing.T) {
	a, _, id := pair(t)
	page := a.login(t)
	body := map[string]string{"pairingId": id, "password": "adivinha"}
	if response, text := page.post("/api/mesh/terminal/tickets", body, nil); response.StatusCode != http.StatusForbidden || strings.Contains(text, "ticket") {
		t.Errorf("senha errada: %d %s", response.StatusCode, text)
	}
	if end := page.open(id, func(r *flow.Request) { r.Ticket = "inventado" }).notice(flow.TypeClosed); end.Reason != "identity" {
		t.Errorf("bilhete inventado: %+v", end)
	}
	used := page.ticket(id)
	page.open(id, func(r *flow.Request) { r.Ticket = used }).ready()
	if end := page.open(id, func(r *flow.Request) { r.Ticket = used }).notice(flow.TypeClosed); end.Reason != "identity" {
		t.Errorf("bilhete repetido: %+v", end)
	}
	stolen := page.ticket(id)
	if end := a.login(t).open(id, func(r *flow.Request) { r.Ticket = stolen }).notice(flow.TypeClosed); end.Reason != "identity" {
		t.Errorf("bilhete de outra sessao: %+v", end)
	}
	for range entry.MaxPerNode - 1 {
		page.open(id, nil).ready()
	}
	if end := page.open(id, nil).notice(flow.TypeClosed); end.Reason != "limit" {
		t.Errorf("limite: %+v", end)
	}
	// As tentativas gastam o mesmo limite do login. Ao mesmo tempo, para o minuto
	// da contagem nao passar numa maquina lenta.
	codes := make(chan int, 12)
	for range cap(codes) {
		go func() {
			response, _ := page.post("/api/mesh/terminal/tickets", body, nil)
			codes <- response.StatusCode
		}()
	}
	stopped := false
	for range cap(codes) {
		stopped = <-codes == http.StatusTooManyRequests || stopped
	}
	if !stopped {
		t.Error("adivinhar a senha sem limite")
	}
}
