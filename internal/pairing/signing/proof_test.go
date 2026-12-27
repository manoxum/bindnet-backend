package signing

import (
	"strconv"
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

func TestACopiedRequestStopsWorking(t *testing.T) {
	replays, now := &Replays{}, time.Now()
	at := strconv.FormatInt(now.Unix(), 10)
	if !replays.Fresh("p", "a", at, now) {
		t.Fatal("o primeiro pedido tem de passar")
	}
	if !replays.Fresh("p", "a", at, now.Add(time.Second)) {
		t.Fatal("a mesma tentativa por outro canal, logo a seguir, tem de passar")
	}
	if replays.Fresh("p", "a", at, now.Add(11*time.Second)) || replays.Fresh("p", "a", at, now.Add(signatureWindow)) {
		t.Fatal("um pedido copiado da rede voltou a ser aceite dentro da janela")
	}
	if !replays.Fresh("p", "b", at, now.Add(11*time.Second)) {
		t.Fatal("outro pedido tem de passar")
	}
	if replays.Fresh("p", "c", "ontem", now) {
		t.Fatal("instante inválido aceite")
	}
}

// Um celular com Wi-Fi fraco repete o mesmo pedido: no mesmo segundo (a mesma
// assinatura, que chega atrasada) e, depois, assinado de novo a cada tentativa,
// durante horas.
func TestAPhoneOnWeakWifiIsNeverRefused(t *testing.T) {
	replays, start := &Replays{}, time.Now()
	key := "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	for second := 0; second < 3*maxPerPairing; second++ {
		sent := start.Add(time.Duration(second) * time.Second)
		signature := Sign(key, "POST", "/api/mesh/pairing/p/control", sent.Unix(), nil)
		at := strconv.FormatInt(sent.Unix(), 10)
		// Tres copias da mesma tentativa: a ultima demorou nove segundos a chegar.
		for _, late := range []time.Duration{0, 400 * time.Millisecond, 9 * time.Second} {
			if !replays.Fresh("p", signature, at, sent.Add(late)) {
				t.Fatalf("tentativa do segundo %d recusada (atraso %s)", second, late)
			}
		}
	}
	if len(replays.seen["p"]) > maxPerPairing {
		t.Fatalf("a memoria passou do limite: %d", len(replays.seen["p"]))
	}
}

func TestRememberedSignaturesAreBoundedPerPairing(t *testing.T) {
	replays, now := &Replays{}, time.Now()
	old, current := strconv.FormatInt(now.Add(-time.Hour).Unix(), 10), strconv.FormatInt(now.Unix(), 10)
	for i := 0; i < maxPerPairing; i++ {
		replays.Fresh("velho", strconv.Itoa(i), old, now)
		replays.Fresh("cheio", strconv.Itoa(i), current, now)
	}
	if !replays.Fresh("velho", "novo", current, now) || len(replays.seen["velho"]) != 1 {
		t.Fatalf("as assinaturas fora da janela deviam sair: %d", len(replays.seen["velho"]))
	}
	if replays.Fresh("cheio", "novo", current, now) || !replays.Fresh("outro", "novo", current, now) {
		t.Fatal("quem enche a sua conta nao pode gastar a dos outros")
	}
}
