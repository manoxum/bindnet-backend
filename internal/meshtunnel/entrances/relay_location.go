package entrances

import (
	"fmt"

	"bindnet/backend/internal/exposure"
)

// RelayPath e o prefixo por onde o backend recebe um pedido a repassar.
const RelayPath = "/_bindnet_relay"

// relayLocation entrega ao backend o pedido de um par (A) a um servico de outro
// (C): e ele que o autoriza, o segue e o corta se for retirado. O caminho pedido
// vai atras de RelayPath, sem ser descodificado, para nunca cair noutra rota do
// backend. entrance diz por onde entrou ("direct" ou "gateway").
func relayLocation(entrance, backendPort string) string {
	clear := ""
	if entrance == "direct" {
		clear = "        if ($scheme = http) { return 404; }\n"
	}
	return fmt.Sprintf(`    if ($http_x_bindnet_relay_to != "") { rewrite ^ %[1]s last; }
    location = %[1]s {
        internal;
%[2]s        client_max_body_size 0;
        proxy_request_buffering off;
        proxy_buffering off;
        proxy_pass http://%[3]s:%[4]s%[1]s$request_uri;
        proxy_http_version 1.1;
        proxy_set_header X-Bindnet-Entrance %[5]s;
        proxy_set_header X-Original-IP $remote_addr;
%[6]s        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $bindnet_connection;
        proxy_read_timeout 300s;
        proxy_send_timeout 300s;
    }
`, RelayPath, clear, hostFromNginx, backendPort, entrance, exposure.ConnectionHeaders("        "))
}
