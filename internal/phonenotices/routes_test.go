package phonenotices

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing"
)

type fakePairings struct{ live bool }

func (f *fakePairings) SignedMobile(r *http.Request, id string, _ []byte) (pairing.Pairing, error) {
	if !f.live || r.Header.Get("X-Test") != "signed" {
		return pairing.Pairing{}, errors.New("recusado")
	}
	return pairing.Pairing{ID: id, PeerName: "Telefone", SharedKey: "00"}, nil
}

func (f *fakePairings) MobileLive(_ context.Context, id string) (pairing.Pairing, bool) {
	return pairing.Pairing{ID: id}, f.live
}

func TestOnlyASignedPhoneWritesAndUnpairingForgets(t *testing.T) {
	store, pairings := NewStore(), &fakePairings{live: true}
	send := func(signed string) int {
		request := httptest.NewRequest(http.MethodPut, "/api/mesh/pairing/p/notices", strings.NewReader(`{"rev":"r1","notices":[{"id":"a"}]}`))
		request.SetPathValue("id", "p")
		request.Header.Set("X-Test", signed)
		response := httptest.NewRecorder()
		receive(pairings, store)(response, request)
		return response.Code
	}
	if send("") != http.StatusUnauthorized || len(store.Views()) != 0 {
		t.Fatal("um pedido por assinar não pode escrever")
	}
	if send("signed") != http.StatusOK || len(store.Views()) != 1 {
		t.Fatal("o celular emparelhado devia escrever")
	}
	pairings.live = false
	store.Sweep(context.Background(), pairings)
	if len(store.Views()) != 0 {
		t.Fatal("desemparelhar devia apagar tudo")
	}
}

func TestTheGatewayOnlyCarriesTheEnd(t *testing.T) {
	store, pairings := NewStore(), &fakePairings{live: true}
	send := func(channel, body string) int {
		request := httptest.NewRequest(http.MethodPut, "/api/mesh/pairing/p/notices", strings.NewReader(body))
		request.SetPathValue("id", "p")
		request.Header.Set("X-Test", "signed")
		request.Header.Set("X-Bindnet-Channel", channel)
		request.Header.Set("X-Forwarded-For", "192.0.2.7")
		response := httptest.NewRecorder()
		receive(pairings, store)(response, request)
		return response.Code
	}
	const notices = `{"rev":"r1","notices":[{"id":"a"}]}`
	if send("gateway", notices) != http.StatusForbidden || len(store.Views()) != 0 {
		t.Fatal("os avisos não podem entrar pelo gateway")
	}
	if send("direct", notices) != http.StatusOK || len(store.Views()) != 1 {
		t.Fatal("na rede local deviam entrar")
	}
	if send("gateway", `{"rev":""}`) != http.StatusOK || len(store.Views()) != 0 {
		t.Fatal("desligar longe de casa devia apagar tudo")
	}
}
