package firstrun

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"bindnet/backend/internal/nginxconf"
	"bindnet/backend/internal/platform/config"
	"bindnet/backend/internal/workerapi"
)

// siteName ordena depois dos outros sites: sem default_server, o nginx usa o
// primeiro para nomes desconhecidos, e isso nao pode mudar.
const siteName = "zz-bindnet-localhost"

// server_name em expressao regular de proposito: assim nem o dns-provider nem a
// exposicao automatica tomam localhost por um nome deste no.
const siteHead = "# Gerado pelo Bindnet: http://localhost neste computador.\nserver {\n listen 80;\n listen [::]:80;\n server_name ~^(localhost|127[.]0[.]0[.]1)$;\n"

// proxySite mostra o assistente em http://localhost.
func proxySite() string {
	upstream := config.Getenv("SETUP_UPSTREAM", "http://backend:"+config.Getenv("BACKEND_PORT", "8090"))
	return siteHead + fmt.Sprintf(` resolver 127.0.0.11 valid=10s ipv6=off;
 set $setup_upstream %s;
 location = / {
  proxy_pass $setup_upstream/bindnet-setup;
  proxy_set_header Host $host;
 }
 location / {
  return 302 http://$host/;
 }
}
`, upstream)
}

// redirectSite leva http://localhost ao painel depois de configurado.
func redirectSite(panel string) string {
	return siteHead + " return 302 " + panel + "/;\n}\n"
}

var otherLocalhost = regexp.MustCompile(`(?m)^[^#\n]*\bserver_name\s[^;]*\blocalhost\b`)

// writeSite grava o site, a menos que o operador ja tenha um para localhost.
func writeSite(root, content string) error {
	enabled, err := filepath.Glob(filepath.Join(root, "sites-enabled", "*"))
	if err != nil {
		return err
	}
	for _, path := range enabled {
		if filepath.Base(path) == siteName {
			continue
		}
		if other, err := nginxconf.ReadSite(root, path); err == nil && otherLocalhost.Match(other) {
			return nil
		}
	}
	for _, dir := range []string{"sites-available", "sites-enabled"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
			return err
		}
	}
	// Reescrito no lugar: no Windows o site ativo e uma ligacao fixa a este.
	if err := os.WriteFile(filepath.Join(root, "sites-available", siteName), []byte(content), 0644); err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(root, "sites-enabled", siteName)); err == nil {
		return nil
	}
	return nginxconf.Enable(root, siteName)
}

// keepSite grava o site e recarrega o nginx, esperando que ele ja esteja a correr.
func keepSite(ctx context.Context, worker *workerapi.Client, content string) {
	root := config.Getenv("NGINX_CONFIG_PATH", "/nginx-config")
	for {
		err := writeSite(root, content)
		if err == nil {
			err = worker.Call(ctx, http.MethodPost, "/edge/reload", nil, nil)
		}
		if err == nil {
			return
		}
		if !strings.Contains(err.Error(), "context canceled") {
			log.Printf("[backend] a preparar http://localhost: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}
