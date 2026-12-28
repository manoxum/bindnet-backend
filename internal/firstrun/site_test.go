package firstrun

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSiteRewritesOwnAndKeepsOperators(t *testing.T) {
	root := t.TempDir()
	read := func() string {
		data, _ := os.ReadFile(filepath.Join(root, "sites-enabled", siteName))
		return string(data)
	}
	if err := writeSite(root, proxySite()); err != nil || !strings.Contains(read(), "/bindnet-setup") {
		t.Fatal(err, read())
	}
	if err := writeSite(root, redirectSite("https://admin.bindnet.casa.lan")); err != nil || strings.Contains(read(), "proxy_pass") ||
		!strings.Contains(read(), "return 302 https://admin.bindnet.casa.lan/;") {
		t.Fatal(err, read())
	}
	other := t.TempDir()
	os.MkdirAll(filepath.Join(other, "sites-enabled"), 0755)
	os.WriteFile(filepath.Join(other, "sites-enabled", "meu"), []byte("server { server_name localhost; }"), 0644)
	if err := writeSite(other, proxySite()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(other, "sites-enabled", siteName)); !os.IsNotExist(err) {
		t.Fatal("o site do operador devia ter ficado sozinho")
	}
}
