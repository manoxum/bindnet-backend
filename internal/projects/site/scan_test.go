package site

import (
	"os"
	"path/filepath"
	"testing"

	"bindnet/backend/internal/meshtunnel/localsites"
)

// E por esta leitura que um celular emparelhado recebe o projeto na lista.
func TestPhonesFindTheProject(t *testing.T) {
	root := t.TempDir()
	for _, folder := range []string{"sites-available", "sites-enabled"} {
		_ = os.MkdirAll(filepath.Join(root, folder), 0o755)
		_ = os.WriteFile(filepath.Join(root, folder, FileName("loja")), []byte(Render(example())), 0o644)
	}
	names := localsites.Names(root)
	secure := false
	for _, name := range names { // uma entrada por porta; o catalogo junta-as
		if name.Name != "loja.local.com" {
			t.Fatalf("nome inesperado: %+v", name)
		}
		secure = secure || name.TLS
	}
	if !secure {
		t.Fatalf("falta o projeto em HTTPS: %+v", names)
	}
}
