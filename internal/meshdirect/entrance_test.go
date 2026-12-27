package meshdirect

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/meshtunnel/tunnels"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/sealed/sealedtest"
	"bindnet/backend/internal/pairing/signing"
)

// ask pede como o nginx deste no.
func (r *rig) ask(method, path, body string, headers ...string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, "/", strings.NewReader(body))
	if body == "" {
		request.Body = http.NoBody
	}
	request.RequestURI = tunnels.DirectPath + "/" + pairID + path
	request.Header.Set(pairing.HeaderEdge, pairing.EdgeToken(pairID, "aabb"))
	request.Header.Set(tunnels.HeaderHost, "app.ana.bnet.com")
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	r.Wrap(http.NotFoundHandler()).ServeHTTP(w, request)
	return w
}

// O pedido chega como foi feito, com o token preso a ligacao e nenhum outro.
func TestARequestTravelsAsItWasAsked(t *testing.T) {
	var got *http.Request
	var body string
	r := start(t, func(w http.ResponseWriter, request *http.Request) {
		raw, _ := io.ReadAll(request.Body)
		got, body = request, string(raw)
		w.Header().Set("X-Accel-Redirect", "/_bindnet_authz")
		w.WriteHeader(http.StatusTeapot)
	})
	w := r.ask("POST", "/a%2Fb//c/../d?x=%20y", "ola", "X-Forwarded-For", "192.0.2.7", "X-Bindnet-Relay-For", "outro", "X-Original-IP", "10.91.0.1", "X-Bindnet-Entrance", "gateway", pairing.HeaderToken, "inventado")
	if w.Code != http.StatusTeapot || got.RequestURI != "/a%2Fb//c/../d?x=%20y" || body != "ola" || got.Host != pairing.DirectDomain {
		t.Fatal(w.Code, got.RequestURI, body, got.Host)
	}
	certificate := signing.ClientCertificate(got.Header.Get(signing.HeaderClientCertificate))
	if got.Header.Get("X-Bindnet-Host") != "app.ana.bnet.com" || got.Header.Get("X-Forwarded-For") != "192.0.2.7" || !signing.HoldsBound(pairID, "aabb", got.Header.Get(pairing.HeaderBound), certificate) {
		t.Error(got.Header)
	}
	for _, name := range []string{"X-Bindnet-Relay-For", "X-Original-Ip", "X-Bindnet-Entrance", pairing.HeaderEdge, pairing.HeaderToken} {
		if got.Header.Get(name) != "" {
			t.Error("passou", name)
		}
	}
	if len(w.Header().Values("X-Accel-Redirect")) != 0 {
		t.Error("o outro no mandou no nginx deste", w.Header())
	}
	// A ligacao reaproveita-se.
	if r.ask("GET", "/", ""); r.agent.Opened.Load() != 1 {
		t.Error("abriu", r.agent.Opened.Load())
	}
}

// Sem caminho nenhum diz-se; nunca se vai por um mais fraco.
func TestWithoutAPathNothingLeaves(t *testing.T) {
	r := start(t, func(http.ResponseWriter, *http.Request) { t.Error("chegou ao outro no") })
	for name, change := range map[string]func(){
		"sem agente":           func() { r.status.Store("") },
		"sem canal":            func() { r.status.Store(`{"services":{}}`) },
		"so o gateway ligado":  func() { r.status.Store(strings.Replace(online, "p2p", "gateway", 1)) },
		"o agente recusa":      func() { r.agent.To = nil },
		"os dois nao aceitam":  func() { r.known.accepted.Store(false) },
		"outra CA":             func() { r.known.pair.PeerCA = sealedtest.New(t).PEM },
		"emparelhado sem a CA": func() { r.known.pair.PeerCA = "" },
	} {
		to, pair := r.agent.To, r.known.pair
		change()
		r.Forget()
		if w := r.ask("POST", "/", "ola"); w.Code != http.StatusBadGateway {
			t.Errorf("%s: %d %v", name, w.Code, w.Header())
		}
		r.agent.To, r.known.pair = to, pair
		r.known.accepted.Store(true)
		r.status.Store(online)
	}
}

// Uma queda a meio: o que nao se pode repetir nunca se repete.
func TestAPostIsNeverRepeated(t *testing.T) {
	calls := 0
	r := start(t, func(http.ResponseWriter, *http.Request) { calls++; panic(http.ErrAbortHandler) })
	w := r.ask("POST", "/", "ola")
	if w.Code != http.StatusBadGateway || calls != 1 || !strings.Contains(w.Body.String(), pairing.ErrMaybeDone.Error()) {
		t.Fatal(w.Code, w.Body, calls)
	}
}

func TestOnlyTheEdgeOfThisNodeEnters(t *testing.T) {
	r := start(t, func(http.ResponseWriter, *http.Request) { t.Error("chegou ao outro no") })
	// O token que se mostra ao outro no tambem nao abre esta porta.
	for _, token := range []string{"", pairID + ".errado", pairing.EdgeToken(pairID, "ccdd"), pairing.Token(pairID, "aabb")} {
		if w := r.ask("GET", "/", "", pairing.HeaderEdge, token); w.Code != http.StatusUnauthorized {
			t.Error(token, w.Code)
		}
	}
}
