package meshrelay

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/sealed/sealedtest"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"
)

// O que B recusa a A: cada linha e um pedido que A podia forjar.
func TestMiddleRefusesForgedRequests(t *testing.T) {
	n := three(t)
	n.repass(t)
	within(t, quick, "A saber da rota", func() bool { return n.used(t) == n.ab })
	reached := false
	n.c.origin = func(http.ResponseWriter, *http.Request) { reached = true }
	set := func(name string, values ...string) func(*http.Request) {
		return func(r *http.Request) { r.Header[http.CanonicalHeaderKey(name)] = values }
	}
	for name, attempt := range map[string]struct {
		change func(*http.Request)
		status int
	}{
		"sem token":                {set(pairing.HeaderBound), 403},
		"token de outro par":       {set(pairing.HeaderBound, n.bc+".0000"), 403},
		"token partido":            {set(pairing.HeaderBound, "';--"), 403},
		"token de outra ligacao":   {set(pairing.HeaderBound, signing.Bound(n.ab, n.key(t), []byte("outro certificado"))), 403},
		"nome nao repassado":       {set("X-Bindnet-Host", "outro.c.bnet.com"), 403},
		"nome de B":                {set("X-Bindnet-Host", "app.b.bnet.com"), 403},
		"sem nome":                 {set("X-Bindnet-Host"), 403},
		"dono errado":              {set(pairing.HeaderRelayTo, strings.Repeat("d", 32)), 403},
		"dono partido":             {set(pairing.HeaderRelayTo, "../../etc"), 403},
		"dono e B (volta)":         {set(pairing.HeaderRelayTo, fpB), 508},
		"dono e A (volta)":         {set(pairing.HeaderRelayTo, fpA), 508},
		"ja vem de outro (saltos)": {set(pairing.HeaderRelayFor, strings.Repeat("e", 32)), 508},
	} {
		if status := n.status(t, attempt.change); status != attempt.status {
			t.Errorf("%s: %d, esperado %d", name, status, attempt.status)
		}
	}
	if reached {
		t.Fatal("um pedido forjado chegou a C")
	}
}

func (n *nodes) key(t *testing.T) string {
	p, err := store.Get(context.Background(), n.a.Node.DB, n.ab)
	if err != nil {
		t.Fatal(err)
	}
	return p.SharedKey
}

// O que C recusa a B: um B alterado nao faz passar o que C nao autorizou.
func TestOwnerRefusesWhatItDidNotAllow(t *testing.T) {
	n := three(t)
	p, err := store.Get(context.Background(), n.c.Node.DB, n.bc)
	if err != nil {
		t.Fatal(err)
	}
	ask := func(origins ...string) bool {
		r := httptest.NewRequest("GET", "/", nil)
		sealedtest.Show(r.Header, p.ID, p.SharedKey, n.b.ca.Leaf(t, "B").Certificate[0])
		r.Header.Set("X-Original-Host", service)
		r.Header.Set("X-Original-IP", n.b.ip)
		for _, origin := range origins {
			r.Header.Add(pairing.HeaderRelayFor, origin)
		}
		return n.c.Gate.Authorize(context.Background(), r)
	}
	if !ask() || !ask(fpA) {
		t.Fatal("C recusou o proprio B, ou o repasse que deixou")
	}
	for name, origins := range map[string][]string{
		"origem e C (volta)": {fpC},
		"origem e B":         {fpB},
		"duas origens":       {fpA, strings.Repeat("d", 32)},
		"duas num cabecalho": {fpA + "," + strings.Repeat("d", 32)},
		"origem partida":     {"nao-e-uma-identidade"},
	} {
		if ask(origins...) {
			t.Errorf("%s: C aceitou", name)
		}
	}
	n.offer(t, nil)
	if !ask() {
		t.Fatal("B perdeu o acesso proprio")
	}
	if ask(fpA) {
		t.Fatal("C aceitou a favor de A depois de tirar a marca")
	}
}

// Sem voltas: o servico de C nao volta a C, e o que A recebe por B nao aparece
// entre o que A pode repassar (no maximo um intermediario).
func TestNoCycles(t *testing.T) {
	n := three(t)
	ctx := context.Background()
	choice := []pairing.RelayChoice{{Service: service, OwnerFingerprint: fpC}}
	if n.b.Relay.Set(ctx, n.bc, choice) == nil {
		t.Fatal("B aceitou repassar a C o servico do proprio C")
	}
	n.repass(t)
	ac := pair(t, n.a, n.c, []string{"app.a.bnet.com"}, nil)
	n.sync()
	within(t, quick, "A saber da rota", func() bool { return n.used(t) == n.ab })
	if choices, err := n.a.Relay.Choices(ctx); err != nil || len(choices) != 0 {
		t.Fatalf("A podia repassar o que ja chega repassado: %+v %v", choices, err)
	}
	if n.a.Relay.Set(ctx, ac, choice) == nil {
		t.Fatal("A aceitou devolver a C o servico dele")
	}
	// O emparelhamento direto ganha assim que C oferece o servico a A.
	if _, err := n.c.Actions.UpdateOffer(ctx, ac, []string{service}, nil, false, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	within(t, quick, "o direto ganhar", func() bool { return n.used(t) == "" })
}

// B confirma quem responde por C: outro computador no IP dele, com um
// certificado que nao e da CA de C, nao recebe o pedido.
func TestMiddleVerifiesTheOwner(t *testing.T) {
	n := three(t)
	n.repass(t)
	within(t, quick, "A saber da rota", func() bool { return n.used(t) == n.ab })
	n.b.channels(t, n.bc, n.a.ip+":443")
	n.b.Node.Auth.Clear()
	n.a.origin = func(http.ResponseWriter, *http.Request) { t.Error("o pedido foi parar a outro no") }
	if status := n.status(t); status != http.StatusBadGateway {
		t.Fatalf("estado = %d", status)
	}
	// Com o canal certo atras do errado, o pedido passa ao seguinte.
	n.b.channels(t, n.bc, n.a.ip+":443", n.c.ip+":443")
	n.b.Node.Auth.Clear()
	response, err := n.request(t, func(r *http.Request) {
		r.Method, r.Body, r.ContentLength = "POST", io.NopCloser(strings.NewReader("corpo")), 5
	})
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("%v %v", response, err)
	}
	response.Body.Close()
}
