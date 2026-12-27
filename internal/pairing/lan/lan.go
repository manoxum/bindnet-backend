// Package lan sela as chamadas ao outro no pela rede local: ja emparelhado, o
// canal direto dele so se usa por HTTPS, com o certificado conferido pela CA que
// ele deu ao emparelhar. A mesma ligacao serve a varias chamadas: o aperto de mao
// so se paga na primeira.
package lan

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
)

const (
	// idleFor fica abaixo dos 75 s com que o nginx fecha.
	idleFor  = 45 * time.Second
	maxPeers = 256
)

// ErrCA: com a CA guardada ilegivel nao se sabe quem responde, e nada segue.
var ErrCA = errors.New("a autoridade de certificados do outro Bindnet não é válida; volte a emparelhar")

type peer struct {
	ca        string
	config    *tls.Config
	transport *http.Transport
}

var known = struct {
	sync.Mutex
	peers map[string]*peer
}{peers: map[string]*peer{}}

// Seal troca uma base em claro pela selada e devolve quem confere o outro no.
// Pelo gateway (https), sem chave ainda (pedido, recusa) ou sem CA guardada, a
// base fica como estava e config vem nil.
func Seal(p model.Pairing, base string) (sealed string, config *tls.Config, transport http.RoundTripper, err error) {
	target, err := url.Parse(base)
	if err != nil {
		return "", nil, nil, err
	}
	if target.Scheme != "http" || p.SharedKey == "" || p.PeerCA == "" {
		return base, nil, nil, nil
	}
	one, err := to(p)
	if err != nil {
		return "", nil, nil, err
	}
	target.Scheme = "https"
	if port := target.Port(); port == "" || port == netaddr.DirectPort {
		target.Host = net.JoinHostPort(target.Hostname(), "443")
	}
	return strings.TrimSuffix(target.String(), "/"), one.config, one.transport, nil
}

func to(p model.Pairing) (*peer, error) {
	known.Lock()
	defer known.Unlock()
	old := known.peers[p.ID]
	if old != nil && old.ca == p.PeerCA {
		return old, nil
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(p.PeerCA)) {
		return nil, ErrCA
	}
	if old != nil {
		old.transport.CloseIdleConnections()
	}
	if len(known.peers) >= maxPeers {
		for id, one := range known.peers {
			one.transport.CloseIdleConnections()
			delete(known.peers, id)
		}
	}
	made := &peer{ca: p.PeerCA, config: &tls.Config{
		RootCAs: roots, ServerName: netaddr.DirectDomain, MinVersion: tls.VersionTLS13, ClientSessionCache: tls.NewLRUClientSessionCache(2),
	}}
	made.transport = &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 4 * time.Second}).DialContext,
		TLSClientConfig:     made.config,
		TLSHandshakeTimeout: 5 * time.Second,
		MaxIdleConnsPerHost: 2,
		IdleConnTimeout:     idleFor,
	}
	known.peers[p.ID] = made
	return made, nil
}
