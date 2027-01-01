package dns

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHostRoutesCarriesOnlyTheSharedNames(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "sites-enabled")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"bindnet-tunnel-loja.local.com", "bindnet-tunnel-ana.bnet.com", "meu.local.com", "bindnet-tunnel-a.loja.local.com"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	config := map[string]string{"BASE_DOMAIN": "00.bnet.com"}
	got := HostRoutes(root, config)
	if got[KeySharedNames] != "a.loja.local.com,loja.local.com" || got["BASE_DOMAIN"] != "00.bnet.com" || len(config) != 1 {
		t.Fatalf("%v (config: %v)", got, config)
	}
}
