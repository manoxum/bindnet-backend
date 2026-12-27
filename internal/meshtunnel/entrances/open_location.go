package entrances

import (
	"fmt"

	"bindnet/backend/internal/exposure"
)

const (
	// OpenPath e o prefixo por onde o backend recebe um pedido que fica aberto (ver
	// meshlive); segue-se o caminho pedido, sem ser descodificado.
	OpenPath = "/_bindnet_open"
	// HeaderOrigin diz ao backend se o site do servico e em HTTPS ou so em HTTP.
	HeaderOrigin = "X-Bindnet-Origin"
)

// openLocation entrega-o ao backend, que o autoriza, o leva ao site do servico e o
// fecha quando o acesso acaba. Tudo o que diz por onde o pedido entrou e escrito aqui:
// quem pede nao o pode escolher.
func openLocation(entrance, backendPort string) string {
	return fmt.Sprintf(`    location = %[1]s {
        internal;
        client_max_body_size 0;
        proxy_request_buffering off;
        proxy_buffering off;
        proxy_pass http://%[2]s:%[3]s%[1]s$request_uri;
        proxy_http_version 1.1;
        proxy_set_header X-Original-Host $http_x_bindnet_host;
        proxy_set_header X-Original-IP $remote_addr;
        proxy_set_header X-Bindnet-TLS-Name $ssl_server_name;
        proxy_set_header X-Bindnet-Via-Gateway 1;
        proxy_set_header X-Bindnet-Entrance %[4]s;
        proxy_set_header %[5]s $bindnet_origin;
%[6]s        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $bindnet_connection;
        proxy_read_timeout 300s;
        proxy_send_timeout 300s;
    }
`, OpenPath, hostFromNginx, backendPort, entrance, HeaderOrigin, exposure.ConnectionHeaders("        "))
}
