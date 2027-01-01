package exposure

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"bindnet/backend/internal/exposure/sites"
)

func TestDesiredAutoSkipsInternalAndMeshNames(t *testing.T) {
	hosts := []string{"admin.drcae.local.com", "bindnet.local.com", "x.xcosta.bnet.com", "console.local"}
	got := desiredAuto(hosts, []string{"local.com"}, []string{"xcosta.bnet.com"})
	want := map[string]string{"admin.drcae.xcosta.bnet.com": "admin.drcae.local.com"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("desejado = %v, esperava %v", got, want)
	}
}

func TestPrepareRejectsInactiveService(t *testing.T) {
	root := t.TempDir()
	available := filepath.Join(root, "sites-available")
	if err := os.MkdirAll(available, 0755); err != nil {
		t.Fatal(err)
	}
	// Site so em sites-available (desativado): o nginx nao o atende.
	if err := os.WriteFile(filepath.Join(available, "old"), []byte("server { listen 80; server_name old.local.com; }"), 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NGINX_CONFIG_PATH", root)
	s := &Service{root: root, ensureCert: func(string, []string) error { return nil }}
	_, err := s.prepare(context.Background(), "old.local.com", "old.xcosta.bnet.com", []string{"xcosta.bnet.com"}, map[string]bool{})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("esperava ErrInvalid para site desativado, veio %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(available, sites.FileName("old.xcosta.bnet.com"))); !os.IsNotExist(statErr) {
		t.Fatal("nenhum site de exposicao devia ter sido gravado")
	}
}

// Uma zona declarada so num site desligado nao esconde o site ativo do mesmo nome.
func TestPrepareIgnoresZoneOfDisabledSite(t *testing.T) {
	root := t.TempDir()
	for path, names := range map[string]string{"sites-available/old": "*.kaxa.local.com kaxa.local.com", "sites-available/kaxa": "kaxa.local.com", "sites-enabled/kaxa": "kaxa.local.com"} {
		file := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("server { listen 443 ssl; server_name "+names+"; }"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	s := &Service{root: root, ensureCert: func(string, []string) error { return nil }}
	wildcard, err := s.prepare(context.Background(), "kaxa.local.com", "kaxa.xcosta.bnet.com", []string{"xcosta.bnet.com"}, map[string]bool{})
	if err != nil || wildcard {
		t.Fatalf("zona = %v, erro = %v", wildcard, err)
	}
}
