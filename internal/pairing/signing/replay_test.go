package signing

import (
	"strconv"
	"testing"
	"time"
)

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
