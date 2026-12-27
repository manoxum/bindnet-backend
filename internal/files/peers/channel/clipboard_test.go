package channel

import (
	"strings"
	"testing"

	"bindnet/backend/internal/pairing"
)

// O mesmo valor de provesItIsForTheClipboard no app.
func TestClipProof(t *testing.T) {
	pr := pairing.Pairing{ID: "p1", SharedKey: strings.Repeat("ab", 32)}
	signed := []byte("a.txt\n3\nba78")
	const want = "2aa0b29855ac46e5d1fd1be9055e69dc67fea5acfef813a501b574baafd7aa01"
	if got := ClipProof(pr, signed); got != want {
		t.Fatalf("prova = %s", got)
	}
	if ClipProven(pr, []byte("b.txt\n3\nba78"), want) || ClipProven(pr, signed, "") {
		t.Fatal("prova de outro envio, ou vazia, nao vale")
	}
}
