package embedded

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// So a falta do ficheiro quer dizer "nunca se usou": outro erro para o arranque.
func TestOffStopsWhenTheStoreCannotBeChecked(t *testing.T) {
	folder := t.TempDir()
	if _, err := OpenAreas(context.Background(), nil, filepath.Join(folder, "x.db"), ModeOff); err != nil {
		t.Fatalf("sem ficheiro: %v", err)
	}
	notFolder := filepath.Join(folder, "ficheiro")
	if err := os.WriteFile(notFolder, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenAreas(context.Background(), nil, filepath.Join(notFolder, "x.db"), ModeOff); err == nil {
		t.Fatal("um erro do stat que nao seja a falta tem de parar o arranque")
	}
}
