package sites

import (
	"fmt"

	"bindnet/backend/internal/platform/config"
)

// AuthorizeLocation e o bloco nginx que pergunta ao backend (emparelhamento,
// ver internal/pairing/access/access.go) se o pedido pode passar: os nomes
// expostos na malha so atendem este computador e Bindnets emparelhados a
// quem o nome foi oferecido. hostVar e a variavel com o nome pedido;
// entrance diz por que entrada do emparelhamento veio o pedido: "gateway"
// (internet) ou "direct" (nunca contam como locais); "" num site comum. O
// nome com que o TLS foi aberto vai junto: o Host la dentro pode ser outro.
func AuthorizeLocation(hostVar, entrance string) string {
	// Num site comum apagam-se: quem pede nao escolhe por onde diz que entrou.
	via, from := `""`, `""`
	if entrance != "" {
		via, from = "1", entrance
	}
	return fmt.Sprintf(`    location = /_bindnet_authz {
        internal;
        proxy_pass http://%s:%s/api/mesh/pairing/authorize;
        proxy_pass_request_body off;
        proxy_set_header Content-Length "";
        proxy_set_header X-Original-Host %s;
        proxy_set_header X-Original-IP $remote_addr;
        proxy_set_header X-Bindnet-TLS-Name $ssl_server_name;
        proxy_set_header X-Bindnet-Pairing $http_x_bindnet_pairing;
        proxy_set_header X-Bindnet-Bound $http_x_bindnet_bound;
%s        proxy_set_header X-Bindnet-Via-Gateway %s;
        proxy_set_header X-Bindnet-Entrance %s;
    }
`, config.HostAddress(), config.Getenv("BACKEND_PORT", "8090"), hostVar, ConnectionHeaders("        "), via, from)
}

// ConnectionHeaders diz ao backend o que o nginx viu da ligacao: o certificado que
// quem pede mostrou, a versao do TLS e a porta de onde veio. Escreve sempre os
// tres: quem pede nao os pode inventar.
func ConnectionHeaders(indent string) string {
	return indent + "proxy_set_header X-Bindnet-Client-Certificate $ssl_client_escaped_cert;\n" +
		indent + "proxy_set_header X-Bindnet-TLS-Version $ssl_protocol;\n" +
		indent + "proxy_set_header X-Original-Port $remote_port;\n"
}

// authorizeDirectives entram no location protegido: consulta e nao deixa o
// token, nem a origem de um pedido repassado, seguir para o servico.
const authorizeDirectives = "        auth_request /_bindnet_authz;\n        proxy_set_header X-Bindnet-Pairing \"\";\n        proxy_set_header X-Bindnet-Bound \"\";\n        proxy_set_header X-Bindnet-Relay-For \"\";\n"
