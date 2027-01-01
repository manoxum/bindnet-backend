package entrances

import (
	"fmt"

	"bindnet/backend/internal/exposure"
	"bindnet/backend/internal/meshtunnel/sites"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/platform/config"
)

// DirectSiteName e o ficheiro do site do canal direto no nginx.
const DirectSiteName = "bindnet-mesh-direct"

// DirectCertificateName e o certificado (CA local) do canal direto.
const DirectCertificateName = "bindnet-mesh-direct"

// RenderDirect gera o site que atende o canal direto dos outros Bindnets da
// rede: o backend so e publicado em 10.91.0.1, por isso o emparelhamento
// (e a troca de ficheiros) entra pelo nginx de borda, na porta 80, com o
// Host pairing.DirectDomain. A porta 443 (certificado da CA local, que o outro
// lado recebeu no emparelhamento) serve os celulares: os servicos locais (nome
// em X-Bindnet-Host, com o token do emparelhamento) e o canal da VPN, que nunca
// vao em claro. Por ela entram tambem os pedidos de um par a um servico que este
// no lhe repassa (ver relay_location.go). O resto e so a API de emparelhamento, que se autentica sozinha
// (pedido inicial aberto, o resto assinado).
//
// Entre computadores tudo entra pela 443, venha da rede local, do agente ou do
// gateway (por dentro de um fio de bytes, ver meshdirect): pede-se o certificado a
// quem liga, sem autoridade nenhuma, porque o token do emparelhamento e que o
// confirma (pairing/signing/bound.go). /_bindnet/sealed diz que este no o faz.
func RenderDirect(names, plain []Name, backendPort string) string {
	certificate, key := sites.CertificatePaths(DirectCertificateName)
	return localOrigins("direct") + fmt.Sprintf(`# Gerado pelo Bindnet: canal direto do emparelhamento entre Bindnets da rede.
# Nao editar a mao: e refeito pelo backend.
server {
    listen 80;
    listen [::]:80;
    listen 443 ssl;
    listen [::]:443 ssl;
    # So para os fios que outros nos abrem: nesta porta nao ha mais nenhum site.
    listen %[10]s ssl;
    ssl_certificate %[4]s;
    ssl_certificate_key %[5]s;
    ssl_protocols TLSv1.3;
    ssl_session_tickets off;
    ssl_verify_client optional_no_ca;
    server_name %[1]s;
    client_max_body_size 128m;
    set $bindnet_connection "";
    if ($http_upgrade != "") { set $bindnet_connection upgrade; }
    # A porta 443 e de todos os sites, e a versao pode ser a que outro aceita.
    if ($ssl_protocol ~ "^TLSv1(\.[12])?$") { return 403; }
    set $bindnet_clear $scheme$uri;
    if ($bindnet_clear ~ "^http/(?!_bindnet/)") { return 404; }
    location /_bindnet/pairing/ {
        client_max_body_size 64k;
        proxy_pass http://%[2]s:%[3]s/api/mesh/pairing/;
        proxy_set_header X-Bindnet-Channel direct;
        proxy_set_header X-Original-Port $remote_port;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
    location ~ ^/_bindnet/pairing/[0-9a-f-]+/files/ {
        client_max_body_size 128m;
        proxy_request_buffering off;
        proxy_read_timeout 1800s;
        proxy_send_timeout 1800s;
        rewrite ^/_bindnet/pairing/(.*)$ /api/mesh/pairing/$1 break;
        proxy_pass http://%[2]s:%[3]s;
        proxy_set_header X-Bindnet-Channel direct;
        proxy_set_header X-Original-Port $remote_port;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
    # announce: um no atras de um NAT mostra-se; reverse: ligacoes que ele deixa em espera;
    # via: procurar um no pela malha.
    location ~ ^/_bindnet/pairing/(announce|[0-9a-f-]+/(agent|ssh|vpn|reverse|announce|via|folder/[0-9a-f]+))$ {
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_buffering off;
        proxy_request_buffering off;
        proxy_read_timeout 86400s;
        proxy_send_timeout 86400s;
        rewrite ^/_bindnet/pairing/(.*)$ /api/mesh/pairing/$1 break;
        proxy_pass http://%[2]s:%[3]s;
        proxy_set_header X-Bindnet-Channel direct;
        proxy_set_header X-Original-Port $remote_port;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
    location = /_bindnet/sealed { return 204; }
    location /_bindnet/ { return 404; }
%[9]s%[6]s%[7]s}
# Descarga do app Android pelo IP deste computador (QR do painel); mais nada.
server {
    listen 80;
    listen [::]:80;
    server_name "~^\d{1,3}(?:\.\d{1,3}){3}$";
%[8]s    location / { return 404; }
}
`, pairing.DirectDomain, hostFromNginx, backendPort, certificate, key, exposure.AuthorizeLocation("$http_x_bindnet_host", "direct"), serviceLocation("direct", names, plain, backendPort), appLocation(backendPort), relayLocation("direct", backendPort), config.TunnelListen())
}
