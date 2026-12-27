// Package site gera o site do nginx de borda de um projeto em desenvolvimento.
package site

import (
	"fmt"
	"strings"
)

// Spec sao valores ja validados (ver rules): nada aqui e texto livre.
type Spec struct {
	Name, Domain, CertPath, KeyPath string
	// Bridge e RelayPort: o encaminhador do programa de computador. Port e a
	// porta do proprio projeto, que ele espera ver no cabecalho Host.
	Bridge          string
	Port, RelayPort int
	HTTPS           bool
}

// FileName e o nome do site e do certificado no nginx.
func FileName(name string) string { return "bindnet-project-" + name }

// Render gera o site. O Host e a Origin passam a ser os de localhost: o Vite, o
// Next, o Django e outros recusam nomes que nao conhecem. O server_name exato ja
// faz a verificacao que eles fariam; uma Origin de outro site passa intacta, para
// o projeto a continuar a recusar.
func Render(s Spec) string {
	scheme := "http"
	if s.HTTPS {
		scheme = "https"
	}
	local := fmt.Sprintf("%s://localhost:%d", scheme, s.Port)
	return strings.NewReplacer(
		"{domain}", s.Domain, "{cert}", s.CertPath, "{key}", s.KeyPath, "{local}", local,
		"{port}", fmt.Sprint(s.Port), "{upstream}", fmt.Sprintf("%s://%s:%d", scheme, s.Bridge, s.RelayPort),
		"{stopped}", page("O projeto "+s.Name+" está parado", "Inicie-o no computador. Esta página volta a tentar sozinha.", true),
		"{outside}", page("Só na rede local", "Este projeto em desenvolvimento só se abre na rede deste computador ou num celular emparelhado.", false),
	).Replace(template)
}

const template = `# Gerado pelo Bindnet: projeto em desenvolvimento (pagina Projetos).
# Nao editar a mao: e refeito e apagado pelo backend.
server {
    listen 80;
    listen [::]:80;
    server_name {domain};
    if ($host != "{domain}") { return 421; }
    return 308 https://$host$request_uri;
}
server {
    listen 443 ssl;
    listen [::]:443 ssl;
    server_name {domain};
    ssl_certificate {cert};
    ssl_certificate_key {key};
    ssl_protocols TLSv1.2 TLSv1.3;

    # Sem default_server, o primeiro site do nginx recebe os nomes que ninguem tem.
    if ($host != "{domain}") { return 421; }

    # Nunca publico: so enderecos privados. Os celulares emparelhados chegam
    # por 127.0.0.1, depois da autorizacao do emparelhamento.
    allow 127.0.0.0/8;
    allow 10.0.0.0/8;
    allow 172.16.0.0/12;
    allow 192.168.0.0/16;
    allow 169.254.0.0/16;
    allow ::1;
    allow fc00::/7;
    allow fe80::/10;
    deny all;

    # So os erros do proprio nginx: os do projeto passam como sao.
    error_page 403 = @outside;
    error_page 502 504 = @stopped;

    set $project_connection "";
    if ($http_upgrade) { set $project_connection upgrade; }
    set $project_origin $http_origin;
    if ($http_origin = "https://{domain}") { set $project_origin "{local}"; }

    client_max_body_size 0;

    location / {
        proxy_pass {upstream};
        proxy_http_version 1.1;
        proxy_set_header Host localhost:{port};
        proxy_set_header Origin $project_origin;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Host $host;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $project_connection;
        proxy_redirect {local}/ https://$host/;
        proxy_cookie_domain localhost $host;
        proxy_connect_timeout 5s;
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
        proxy_buffering off;
        proxy_request_buffering off;
    }
    location @stopped {
        default_type text/html;
        charset utf-8;
        add_header Cache-Control no-store always;
        add_header Retry-After 5 always;
        return 503 '{stopped}';
    }
    location @outside {
        default_type text/html;
        charset utf-8;
        add_header Cache-Control no-store always;
        return 403 '{outside}';
    }
}
`

// page e uma pagina inteira numa linha. Sem plicas, chavetas, cardinais nem
// cifroes: o nginx expande $ e quem le os sites conta chavetas e corta comentarios.
func page(title, text string, retry bool) string {
	refresh := ""
	if retry {
		refresh = `<meta http-equiv="refresh" content="5">`
	}
	return `<!doctype html><html lang="pt"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">` +
		refresh + `<title>` + title + `</title></head><body style="margin:0;min-height:100vh;display:grid;place-items:center;` +
		`background:rgb(13,17,28);color:rgb(241,244,248);font-family:system-ui,sans-serif"><main style="max-width:26rem;padding:24px;text-align:center">` +
		`<h1 style="font-size:1.4rem">` + title + `</h1><p style="line-height:1.5;color:rgb(152,163,181)">` + text + `</p></main></body></html>`
}
