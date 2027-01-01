package edgenames

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Um pedido registado pode trazer qualquer texto: nunca conta como site.
func TestScanIgnoresTheRequestLog(t *testing.T) {
	root := t.TempDir()
	for path, text := range map[string]string{
		"conf.d/site.conf":            "server { server_name verdadeiro.local.com; }",
		"bindnet-logs/requests.jsonl": `{"u":"/?server_name falso.local.com;"}`,
		"logs/access.log":             `"GET /?server_name falso.local.com; HTTP/1.1"`,
		"temp/corpo":                  "server_name falso.local.com;",
		"conf.d/enorme.log":           "server_name falso.local.com;" + strings.Repeat(" ", maxConfigBytes),
	} {
		file := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	servers := Scan(root)
	if len(servers) != 1 || servers[0].Name != "verdadeiro.local.com" {
		t.Fatalf("sites encontrados: %+v", servers)
	}
}
