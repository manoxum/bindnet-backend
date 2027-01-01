package auth

import (
	"net"
	"net/http"
	"net/url"
	"strings"
)

// foreignOrder diz se outro site mandou o navegador de quem tem sessao mudar alguma coisa
// aqui. O cookie Strict nao chega: os sites *.local.com contam como o mesmo site, e um deles
// pode ser de outro no. Programas sem navegador nao mandam o cabecalho.
func foreignOrder(r *http.Request) bool {
	if r.Header.Get("Upgrade") == "" {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			return false
		}
	}
	if from := r.Header.Get("Sec-Fetch-Site"); from != "" {
		return from == "same-site" || from == "cross-site"
	}
	// Em HTTP simples o navegador nao o manda: compara-se o nome de onde veio o pedido.
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	page, err := url.Parse(origin)
	return err != nil || !strings.EqualFold(page.Hostname(), nameOf(r.Host))
}

func nameOf(host string) string {
	if name, _, err := net.SplitHostPort(host); err == nil {
		return name
	}
	return strings.Trim(host, "[]")
}
