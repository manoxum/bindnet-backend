package channel

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/url"
	"time"

	"bindnet/backend/internal/pairing"
)

// TLSPort e a porta TLS do canal direto do outro no (o mesmo site que serve os
// celulares e os tuneis). Variavel so para os testes.
var TLSPort = "443"

// sealedDial: sem resposta neste prazo passa-se ao canal seguinte.
const sealedDial = 5 * time.Second

// sealedBase troca o canal direto em claro pelo mesmo canal por TLS quando o
// emparelhamento guardou a CA do outro no: o conteudo (ficheiros, o que vai
// para a area de transferencia) deixa de se ler na rede local, e quem responde
// tem de ter um certificado dessa CA. Nao ha volta ao canal em claro: com a CA
// conhecida, ou vai cifrado ou nao vai. Sem CA (emparelhamento antigo) e pelo
// gateway (ja HTTPS) fica tudo como estava.
func (p *Channel) sealedBase(pr pairing.Pairing, base string) (*http.Client, string) {
	direct, err := url.Parse(base)
	if err != nil || direct.Scheme != "http" || pr.PeerCA == "" {
		return HTTPClient, base
	}
	client, ok := p.sealed.Load(pr.PeerCA)
	if !ok {
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM([]byte(pr.PeerCA)) {
			return HTTPClient, base
		}
		client, _ = p.sealed.LoadOrStore(pr.PeerCA, &http.Client{
			CheckRedirect: HTTPClient.CheckRedirect,
			Transport: &http.Transport{
				// O certificado e o do canal direto, seja qual for o endereco do no.
				TLSClientConfig:     &tls.Config{RootCAs: roots, ServerName: pairing.DirectDomain, MinVersion: tls.VersionTLS12},
				DialContext:         (&net.Dialer{Timeout: sealedDial}).DialContext,
				TLSHandshakeTimeout: sealedDial,
				MaxIdleConnsPerHost: 2,
				IdleConnTimeout:     time.Minute,
			},
		})
	}
	direct.Scheme, direct.Host = "https", net.JoinHostPort(direct.Hostname(), TLSPort)
	return client.(*http.Client), direct.String()
}
