package peerca

import (
	"context"
	"database/sql"
	"net"
	"net/http"
	"strconv"
	"strings"

	"bindnet/backend/internal/cert/authority"
)

// O pacote peerca busca, pelo backend, a CA publica de outro Bindnet
// (GET /api/mesh/ca dele). O painel corre em HTTPS e o browser bloqueia o
// pedido direto a http://<ip-do-peer>:8090 (conteudo misto); por aqui o
// pedido sai do servidor e chega ao browser na mesma origem. Sem sessao,
// como /api/mesh/ca, para os comandos de instalacao rapida funcionarem
// noutros dispositivos. So vai a hosts que este no ja conhece como peers
// (emparelhados ou canais das rotas da malha) e so ao caminho fixo da CA.

const defaultRemotePanelPort = 8090

func RegisterRoute(mux *http.ServeMux, db *sql.DB) {
	mux.HandleFunc("GET /api/mesh/peers/ca", serve(func(ctx context.Context) (map[string]string, error) {
		return knownPeerHosts(ctx, db)
	}))
}

// stored devolve a CA guardada no emparelhamento. Vale mais do que a que se
// fosse buscar agora por HTTP simples: essa pode te-la trocado quem estiver no
// meio da rede, e acabaria na loja de confianca deste computador.
func stored(known map[string]string, host string) ([]byte, bool) {
	ca := known[host]
	return []byte(ca), ca != "" && validateRemoteCA([]byte(ca)) == nil
}

func serve(knownHosts func(context.Context) (map[string]string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		port := defaultRemotePanelPort
		if raw := r.URL.Query().Get("port"); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil || value < 1 || value > 65535 {
				http.Error(w, "porta inválida", http.StatusBadRequest)
				return
			}
			port = value
		}
		known, err := knownHosts(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		var failures []string
		for _, address := range r.URL.Query()["address"] {
			if gateway := gatewayOrigin(address); gateway != "" {
				if _, found := known[gateway]; !found {
					failures = append(failures, gateway+": não é um Bindnet conhecido por este nó")
					continue
				}
				body, kept := stored(known, gateway)
				if !kept {
					body, err = fetchCA(r.Context(), gateway+"/_bindnet/ca")
				}
				if err != nil {
					failures = append(failures, err.Error())
					continue
				}
				w.Header().Set("Access-Control-Allow-Origin", "*")
				authority.ServeCertificate(w, string(body), "bindnet-ca-"+strings.TrimPrefix(gateway, "https://")+".crt")
				return
			}
			host := strings.TrimSpace(address)
			if h, _, err := net.SplitHostPort(host); err == nil {
				host = h
			}
			if _, found := known[strings.ToLower(host)]; !found {
				failures = append(failures, host+": não é um Bindnet conhecido por este nó")
				continue
			}
			body, kept := stored(known, strings.ToLower(host))
			if !kept {
				body, err = fetchRemoteCA(r.Context(), host, port)
			}
			if err != nil {
				failures = append(failures, err.Error())
				continue
			}
			w.Header().Set("Access-Control-Allow-Origin", "*")
			authority.ServeCertificate(w, string(body), "bindnet-ca-"+host+".crt")
			return
		}
		if len(failures) == 0 {
			http.Error(w, "indique o endereço do Bindnet (address)", http.StatusBadRequest)
			return
		}
		http.Error(w, "não foi possível obter a CA: "+strings.Join(failures, "; "), http.StatusBadGateway)
	}
}
