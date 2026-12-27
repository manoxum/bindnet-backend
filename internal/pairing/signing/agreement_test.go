package signing

import (
	"strings"
	"testing"
)

func vectorParties() (issuer, receiver Party) {
	return Party{strings.Repeat("aa", 32), strings.Repeat("a", 32), "CA-A", strings.Repeat("01", 32)},
		Party{strings.Repeat("bb", 32), strings.Repeat("b", 32), "CA-B", strings.Repeat("02", 32)}
}

// Os mesmos vetores estao no app Android (AgreementTest), calculados a parte.
func TestAgreementVectors(t *testing.T) {
	issuer, receiver := vectorParties()
	const secret = "00112233445566778899aabbccddeeff"
	for name, pair := range map[string][2]string{
		"compromisso": {Commitment(vectorID, issuer), "af9f9f22349524794efbe96c441c3b1f5355d84223eced5dff2622c4b0946f73"},
		"codigo":      {Code(vectorID, issuer, receiver), "842 445"},
		"celular":     {PhoneProof(secret, vectorID, issuer), "da1d0c6cb8d9ca9bf6d7ff7396dddca7e17d95c789cd6e410a8a0a438b75998f"},
		"computador":  {ComputerProof(secret, vectorID, issuer.PublicKey, receiver), "d15e330b55dfb280c7cc36d17168aa727341de562344599f8c92d123c24b6f9a"},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s = %s, esperado %s", name, pair[0], pair[1])
		}
	}
}

// Trocar qualquer escolha depois do compromisso nota-se.
func TestTheCommitmentHoldsEveryChoice(t *testing.T) {
	issuer, receiver := vectorParties()
	commitment, code := Commitment(vectorID, issuer), Code(vectorID, issuer, receiver)
	if !Opens(commitment, vectorID, issuer) {
		t.Fatal("recusou o numero verdadeiro")
	}
	for name, change := range map[string]func(*Party){
		"chave":  func(p *Party) { p.PublicKey = strings.Repeat("cc", 32) },
		"quem e": func(p *Party) { p.Fingerprint = strings.Repeat("c", 32) },
		"CA":     func(p *Party) { p.CA = "CA-C" },
		"numero": func(p *Party) { p.Nonce = strings.Repeat("03", 32) },
	} {
		forged, answered := issuer, receiver
		change(&forged)
		change(&answered)
		if Opens(commitment, vectorID, forged) {
			t.Errorf("abriu com outra %s", name)
		}
		if Code(vectorID, issuer, answered) == code {
			t.Errorf("o codigo nao mudou com outra %s", name)
		}
	}
}
