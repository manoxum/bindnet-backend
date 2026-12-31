package contentstore

import (
	"os"
	"path/filepath"
	"testing"
)

// Sem poder escrever na pasta, as listas ficam na base.
func TestUnwritableFolderKeepsTheListsInTheBase(t *testing.T) {
	t.Cleanup(func() { lists.Store(nil) })
	file := filepath.Join(t.TempDir(), "ficheiro")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if UseDomainFiles(nil, filepath.Join(file, "listas"), true) == nil || domainFile("ads") != "" {
		t.Fatal("a pasta sem escrita tinha de ser recusada")
	}
}
