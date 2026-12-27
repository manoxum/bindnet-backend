package signing

import (
	"testing"
	"time"
)

const (
	vectorKey = "b5d0a7b306726cc4558e6960bf7fdc59ef7a5724d154e090bf9fb2c894277f51"
	vectorID  = "11111111-2222-4333-8444-555555555555"
	vectorAt  = "1766650000"
)

var vectorPath = "/api/mesh/pairing/" + vectorID + "/status"

// Os mesmos vetores estao no app Android (AgreementTest), calculados a parte.
func TestProofVectors(t *testing.T) {
	request := proveRequest(vectorKey, "issuer", "GET", vectorPath, vectorAt, "000102030405060708090a0b0c0d0e0f", nil)
	response := ProveResponse(vectorKey, "receiver", vectorPath, 1766650001, request, []byte("{}"))
	for got, want := range map[string]string{
		request:  "v2.000102030405060708090a0b0c0d0e0f.4145ff21d5bc15e2eb2c44261a221f0ab3081e16d86a83d7630b58cf3cda5b1d",
		response: "v2.700929dbba9097d098e2aa6243a1e57fe3c530f52e8fca3ece463aae550d0d58",
	} {
		if got != want {
			t.Errorf("prova = %s, esperado %s", got, want)
		}
	}
}

func TestARequestIsWorthNothingAnywhereElse(t *testing.T) {
	now := time.Unix(1766650000, 0)
	proof := ProveRequest(vectorKey, "issuer", "GET", vectorPath, now.Unix(), nil)
	check := func(role, method, path, at string, body string, when time.Time) error {
		return CheckRequest(vectorKey, role, method, path, at, proof, []byte(body), when)
	}
	if err := check("issuer", "GET", vectorPath, vectorAt, "", now); err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"devolvido a quem o fez": check("receiver", "GET", vectorPath, vectorAt, "", now),
		"outro metodo":           check("issuer", "POST", vectorPath, vectorAt, "", now),
		"outro caminho":          check("issuer", "GET", vectorPath+"x", vectorAt, "", now),
		"outro corpo":            check("issuer", "GET", vectorPath, vectorAt, "x", now),
		"outro instante":         check("issuer", "GET", vectorPath, "1766650001", "", now),
		"fora da janela":         check("issuer", "GET", vectorPath, vectorAt, "", now.Add(time.Hour)),
	} {
		if err == nil {
			t.Error("aceitou:", name)
		}
	}
	replays := &Replays{}
	if !replays.Once("p", proof, vectorAt, now) || replays.Once("p", proof, vectorAt, now) {
		t.Error("a mesma prova serviu duas vezes")
	}
}

func TestAResponseOnlyAnswersItsRequest(t *testing.T) {
	now, body := time.Unix(1766650000, 0), []byte(`{"state":"active"}`)
	mine := ProveRequest(vectorKey, "issuer", "GET", vectorPath, now.Unix(), nil)
	other := ProveRequest(vectorKey, "issuer", "GET", vectorPath, now.Unix(), nil)
	answer := ProveResponse(vectorKey, "receiver", vectorPath, now.Unix(), mine, body)
	if err := CheckResponse(vectorKey, "receiver", vectorPath, vectorAt, mine, answer, body, now); err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"a outro pedido":  CheckResponse(vectorKey, "receiver", vectorPath, vectorAt, other, answer, body, now),
		"de quem pediu":   CheckResponse(vectorKey, "issuer", vectorPath, vectorAt, mine, answer, body, now),
		"com outro corpo": CheckResponse(vectorKey, "receiver", vectorPath, vectorAt, mine, answer, []byte("{}"), now),
		"sem pedido":      CheckResponse(vectorKey, "receiver", vectorPath, vectorAt, "", answer, body, now),
	} {
		if err == nil {
			t.Error("aceitou a resposta", name)
		}
	}
}
