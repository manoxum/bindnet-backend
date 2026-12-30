package routerconn

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSealUnsealRoundTrip(t *testing.T) {
	key := Keyfile(filepath.Join(t.TempDir(), "router.key"))
	sealed, err := key.Seal("segredo-do-router")
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if sealed == "segredo-do-router" {
		t.Fatal("o texto cifrado não pode ser igual ao original")
	}
	opened, err := key.Unseal(sealed)
	if err != nil {
		t.Fatalf("Unseal: %v", err)
	}
	if opened != "segredo-do-router" {
		t.Fatalf("got %q", opened)
	}
}

func TestUnsealWithWrongKeyFails(t *testing.T) {
	right := Keyfile(filepath.Join(t.TempDir(), "right.key"))
	wrong := Keyfile(filepath.Join(t.TempDir(), "wrong.key"))
	sealed, err := right.Seal("segredo")
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	// Força a existência da chave errada, distinta da certa.
	if _, err := wrong.Seal("outra coisa qualquer"); err != nil {
		t.Fatalf("Seal (wrong): %v", err)
	}
	if _, err := wrong.Unseal(sealed); err == nil {
		t.Fatal("devia ter falhado a abrir com a chave errada")
	}
}

func TestSealNeverRegeneratesExistingKey(t *testing.T) {
	path := Keyfile(filepath.Join(t.TempDir(), "router.key"))
	sealed1, err := path.Seal("a")
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	keyBytes1, _ := os.ReadFile(string(path))
	if _, err := path.Seal("b"); err != nil {
		t.Fatalf("Seal: %v", err)
	}
	keyBytes2, _ := os.ReadFile(string(path))
	if string(keyBytes1) != string(keyBytes2) {
		t.Fatal("a chave mudou entre duas selagens")
	}
	if opened, err := path.Unseal(sealed1); err != nil || opened != "a" {
		t.Fatalf("o segredo antigo deixou de abrir: %v %q", err, opened)
	}
}
