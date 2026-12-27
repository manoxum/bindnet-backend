package remotecontrol

import (
	"encoding/hex"
	"strings"
	"testing"
)

// O app Android tem o mesmo vetor (AccessProofTest): se isto mudar, muda tambem la.
func TestAccessProofVector(t *testing.T) {
	const (
		shared = "b5d0a7b306726cc4558e6960bf7fdc59ef7a5724d154e090bf9fb2c894277f51"
		grant  = "000102030405060708090a0b0c0d0e0f"
	)
	key := accessKey("senha-do-ensaio", "11111111-2222-4333-8444-555555555555")
	got, err := proofOf(key, shared, grant)
	if err != nil || got != "77452531e50e0fdebeb829e8ca6ca98c6b8abf952396686e588fd1f0951fb604" {
		t.Fatalf("prova = %s, %v", got, err)
	}
	if other, _ := proofOf(key, shared, "b"); other == got || hex.EncodeToString(accessKey("outra-senha", "x")) == hex.EncodeToString(key) {
		t.Fatal("a prova tem de depender da senha e do pedido")
	}
	// Quem escutou a rede sabe tudo menos a chave do emparelhamento: mesmo com a
	// senha certa a prova nao confere, por isso nao tem com que comparar tentativas.
	if guess, _ := proofOf(key, strings.Repeat("00", 32), grant); guess == got {
		t.Fatal("a prova adivinha-se sem a chave do emparelhamento")
	}
	if _, err := proofOf(key, "", grant); err == nil {
		t.Fatal("fez uma prova sem chave do emparelhamento")
	}
}
