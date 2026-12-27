package meshdirect

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/meshtunnel/tunnels"
	"bindnet/backend/internal/pairing"
)

// ask pede como o nginx deste no.
func (r *rig) ask(method, path, body string, headers ...string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "/", strings.NewReader(body))
	request.RequestURI = tunnels.DirectPath + "/" + pairID + path
	request.Header.Set(pairing.HeaderToken, pairing.Token(pairID, "aabb"))
	request.Header.Set("X-Bindnet-Host", "app.ana.bnet.com")
	request.Header.Set(tunnels.HeaderNext, "gateway")
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	r.Wrap(http.NotFoundHandler()).ServeHTTP(w, request)
	return w
}

func toGateway(w *httptest.ResponseRecorder) bool {
	return w.Header().Get("X-Accel-Redirect") == tunnels.GatewayLocation && w.Header().Get(tunnels.HeaderUnsent) == "yes"
}

func TestARequestTravelsAsItWasAsked(t *testing.T) {
	var got *http.Request
	var body string
	r := start(t, func(w http.ResponseWriter, request *http.Request) {
		raw, _ := io.ReadAll(request.Body)
		got, body = request, string(raw)
		w.Header().Set("X-Accel-Redirect", "/_bindnet_authz")
		w.Header().Set(tunnels.HeaderUnsent, "yes")
		w.WriteHeader(http.StatusTeapot)
	})
	w := r.ask("POST", "/a%2Fb//c/../d?x=%20y", "ola", "X-Forwarded-For", "192.0.2.7", "X-Bindnet-Relay-For", "outro", "X-Original-IP", "10.91.0.1", "X-Bindnet-Entrance", "gateway")
	if w.Code != http.StatusTeapot || got.RequestURI != "/a%2Fb//c/../d?x=%20y" || body != "ola" || got.Host != pairing.DirectDomain {
		t.Fatal(w.Code, got.RequestURI, body, got.Host)
	}
	if got.Header.Get("X-Bindnet-Host") != "app.ana.bnet.com" || got.Header.Get(pairing.HeaderToken) == "" || got.Header.Get("X-Forwarded-For") != "192.0.2.7" {
		t.Error(got.Header)
	}
	for _, name := range []string{"X-Bindnet-Relay-For", "X-Original-Ip", "X-Bindnet-Entrance", tunnels.HeaderNext} {
		if got.Header.Get(name) != "" {
			t.Error("passou", name)
		}
	}
	if len(w.Header().Values("X-Accel-Redirect"))+len(w.Header().Values(tunnels.HeaderUnsent)) != 0 {
		t.Error("o outro no mandou no nginx deste", w.Header())
	}
	// A ligacao reaproveita-se.
	if r.ask("GET", "/", ""); r.agent.Opened.Load() != 1 {
		t.Error("abriu", r.agent.Opened.Load())
	}
}

// Sem este caminho, tudo segue pelo gateway, tambem um POST: nada chegou a sair.
func TestWhatCannotLeaveGoesToTheGateway(t *testing.T) {
	r := start(t, func(http.ResponseWriter, *http.Request) { t.Error("chegou ao outro no") })
	for name, change := range map[string]func(){
		"sem agente":           func() { r.status.Store("") },
		"sem canal":            func() { r.status.Store(`{"services":{}}`) },
		"so o gateway ligado":  func() { r.status.Store(strings.Replace(online, "p2p", "gateway", 1)) },
		"o agente recusa":      func() { r.agent.To = nil },
		"os dois nao aceitam":  func() { r.known.accepted.Store(false) },
		"outra CA":             func() { _, r.known.pair.PeerCA = certificate(t, pairing.DirectDomain) },
		"emparelhado sem a CA": func() { r.known.pair.PeerCA = "" },
	} {
		to, pair := r.agent.To, r.known.pair
		change()
		r.Forget()
		if w := r.ask("POST", "/", "ola"); !toGateway(w) {
			t.Errorf("%s: %d %v", name, w.Code, w.Header())
		}
		r.agent.To, r.known.pair = to, pair
		r.known.accepted.Store(true)
		r.status.Store(online)
	}
}

// Uma queda a meio: o que se pode repetir segue pelo gateway; o resto da erro.
func TestAPostIsNeverRepeated(t *testing.T) {
	calls := 0
	r := start(t, func(http.ResponseWriter, *http.Request) { calls++; panic(http.ErrAbortHandler) })
	if w := r.ask("POST", "/", "ola"); toGateway(w) || w.Code != http.StatusBadGateway || calls != 1 {
		t.Fatal("POST", w.Code, w.Header(), calls)
	}
	if w := r.ask("GET", "/", ""); !toGateway(w) {
		t.Fatal("GET", w.Code, w.Header())
	}
	// A rede local ja o tinha enviado: nem se tenta.
	before := calls
	if w := r.ask("POST", "/", "ola", tunnels.HeaderSent, "-, 0.004"); toGateway(w) || w.Code != http.StatusBadGateway || calls != before {
		t.Fatal("POST ja enviado", w.Code, calls)
	}
	if w := r.ask("POST", "/", "ola", tunnels.HeaderSent, "-, -"); calls != before+1 {
		t.Fatal("POST por enviar devia seguir", w.Code, calls)
	}
}

func TestOnlyTheEdgeOfThisNodeEnters(t *testing.T) {
	r := start(t, func(http.ResponseWriter, *http.Request) { t.Error("chegou ao outro no") })
	for _, token := range []string{"", pairID + ".errado", pairing.Token(pairID, "ccdd")} {
		if w := r.ask("GET", "/", "", pairing.HeaderToken, token); w.Code != http.StatusUnauthorized {
			t.Error(token, w.Code)
		}
	}
}
