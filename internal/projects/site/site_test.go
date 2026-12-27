package site

import (
	"strings"
	"testing"
)

func example() Spec {
	return Spec{Name: "loja", Domain: "loja.local.com", CertPath: "/etc/nginx/ssl/bindnet-project-loja/server.crt",
		KeyPath: "/etc/nginx/ssl/bindnet-project-loja/server.key", Bridge: "10.91.0.1", Port: 5173, RelayPort: 41234}
}

func TestRender(t *testing.T) {
	content := Render(example())
	for _, want := range []string{"# Gerado pelo Bindnet", "server_name loja.local.com;", "proxy_pass http://10.91.0.1:41234;",
		"proxy_set_header Host localhost:5173;", "deny all;", "error_page 502 504 = @stopped;", `if ($host != "loja.local.com") { return 421; }`, `= "https://loja.local.com"`} {
		if !strings.Contains(content, want) {
			t.Errorf("falta %q", want)
		}
	}
	if strings.Contains(content, "{domain}") || strings.Contains(content, "{local}") {
		t.Error("ficaram marcas por trocar")
	}
	if strings.Count(content, "{") != strings.Count(content, "}") {
		t.Error("chavetas por fechar")
	}
	secure := example()
	secure.HTTPS = true
	if !strings.Contains(Render(secure), "proxy_pass https://10.91.0.1:41234;") {
		t.Error("um projeto em HTTPS pede-se em HTTPS")
	}
}

// As paginas vao dentro de um return do nginx e sao lidas por quem procura os
// server_name (meshtunnel/localsites): estes sinais partiriam uma coisa ou outra.
func TestPagesAreSafeInsideTheConfiguration(t *testing.T) {
	for _, text := range []string{page("Título", "Texto", true), page("Outro", "Texto", false)} {
		if strings.ContainsAny(text, "'{}#$\n\\") {
			t.Fatalf("sinal proibido na pagina: %s", text)
		}
	}
}
