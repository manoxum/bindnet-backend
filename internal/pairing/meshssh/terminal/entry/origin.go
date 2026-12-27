// Package entry decide quem pode abrir um terminal: de que pagina vem o pedido,
// o bilhete de uso unico e quantos ficam abertos.
package entry

import (
	"errors"
	"net/http"
	"net/url"

	"bindnet/backend/internal/auth"
)

// FromPanel recusa pedidos que nao venham de uma pagina deste painel, por HTTPS.
// O browser nao aplica a mesma origem aos WebSocket: sem isto, outro site podia
// abrir um com a sessao da pessoa.
func FromPanel(r *http.Request) error {
	if !auth.OverTLS(r) {
		return errors.New("o terminal só abre com o painel em https://")
	}
	origin, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || origin.Scheme != "https" || origin.Host == "" {
		return errors.New("pedido sem origem válida")
	}
	// Sec-Fetch-Site e escrito pelo browser e compara a origem com o endereco que
	// ele mesmo abriu: serve tambem atras de um tunel que troca o Host.
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-origin":
		return nil
	case "":
		if origin.Host == r.Host {
			return nil
		}
	}
	return errors.New("pedido de outra página recusado")
}
