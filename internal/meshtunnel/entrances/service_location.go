package entrances

import (
	"fmt"
	"strings"
)

// serviceLocation entrega ao site local certo o servico pedido em
// X-Bindnet-Host, depois de o backend confirmar que o emparelhamento do token
// o pode usar. names sao os nomes aceites; plain os que so tem site em HTTP
// (em HTTPS cairiam no default_server do nginx).
func serviceLocation(entrance string, names, plain []Name, backendPort string) string {
	if len(names) == 0 {
		return "    location / {\n        return 421;\n    }\n"
	}
	var body strings.Builder
	fmt.Fprintf(&body, `    location / {
        set $bindnet_target $http_x_bindnet_host;
        if ($bindnet_target !~* "%s") { return 421; }
        set $bindnet_origin https://bindnet_%s_tls;
`, pattern(names), entrance)
	if len(plain) > 0 {
		fmt.Fprintf(&body, "        if ($bindnet_target ~* \"%s\") { set $bindnet_origin http://bindnet_%s_plain; }\n", pattern(plain), entrance)
	}
	// Uma ligacao que fica aberta segue pelo backend, que a sabe cortar.
	body.WriteString(`        set $bindnet_lasting $http_upgrade;
        if ($http_accept ~* "text/event-stream") { set $bindnet_lasting 1; }
        if ($bindnet_lasting != "") { rewrite ^ ` + OpenPath + ` last; }
        auth_request /_bindnet_authz;
        client_max_body_size 0;
        proxy_request_buffering off;
        proxy_set_header X-Bindnet-Pairing "";
        proxy_set_header X-Bindnet-Bound "";
        proxy_set_header X-Bindnet-Challenge "";
        proxy_pass $bindnet_origin;
        proxy_ssl_server_name on;
        proxy_ssl_name $bindnet_target;
        proxy_ssl_verify off;
        proxy_http_version 1.1;
        proxy_set_header Host $bindnet_target;
        proxy_set_header X-Bindnet-Host "";
        proxy_set_header X-Bindnet-Relay-For "";
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto https;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $bindnet_connection;
        proxy_read_timeout 300s;
        proxy_buffering off;
    }
`)
	return body.String() + openLocation(entrance, backendPort)
}

// appLocation serve o APK do app Android a quem le o QR do painel (sem sessao,
// ver internal/mobileapp).
func appLocation(backendPort string) string {
	return fmt.Sprintf("    location = /_bindnet/app/bindnet.apk { proxy_pass http://%s:%s/api/mesh/app/bindnet.apk; }\n", hostFromNginx, backendPort)
}

// localOrigins guarda abertas umas poucas ligacoes aos sites deste nginx: sem isto
// cada pedido pagava aqui mais um aperto de mao TLS, dentro do mesmo computador.
func localOrigins(entrance string) string {
	return fmt.Sprintf(`upstream bindnet_%[1]s_tls {
    server 127.0.0.1:443;
    keepalive 4;
}
upstream bindnet_%[1]s_plain {
    server 127.0.0.1:80;
    keepalive 2;
}
`, entrance)
}
