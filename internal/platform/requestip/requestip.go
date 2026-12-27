// Package requestip preserva o IP de origem atravessando os proxies do Bindnet.
package requestip

import (
	"net"
	"net/http"
	"strings"
)

// ClientIP e o endereco de quem fez o pedido: o ultimo de X-Forwarded-For, que
// e o que o proxy acrescentou. Os anteriores vem do proprio cliente, que la pode
// escrever o que quiser. O gateway, segundo proxy do caminho, volta a por
// no fim o endereco visto pelo primeiro (services/bindnet-gateway/nginx.conf.template).
func ClientIP(r *http.Request) string {
	forwarded := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	if last := strings.TrimSpace(forwarded[strings.LastIndex(forwarded, ",")+1:]); last != "" {
		return last
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}
