package webpush

import (
	"crypto/ecdh"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// Subscription e o que o browser entrega ao inscrever-se.
type Subscription struct {
	Endpoint     string
	P256dh, Auth []byte
}

const maxEndpoint = 1024

var (
	errEndpoint = errors.New("endereço de push inválido: só são aceites serviços públicos por HTTPS")
	errKeys     = errors.New("chaves de push inválidas")
	errAddress  = errors.New("o endereço de push não é público")
)

// Check recusa o que nunca pode ser um servico de push. O nome so e resolvido
// ao ligar: ai decide publicOnly, sobre o IP a que a ligacao vai mesmo.
func (s Subscription) Check() error {
	u, err := url.Parse(s.Endpoint)
	if err != nil || len(s.Endpoint) > maxEndpoint || u.Scheme != "https" || u.User != nil || u.Fragment != "" {
		return errEndpoint
	}
	host := u.Hostname()
	if _, err := netip.ParseAddr(host); err == nil || !strings.Contains(host, ".") || u.Port() != "" && u.Port() != "443" {
		return errEndpoint
	}
	if _, err := ecdh.P256().NewPublicKey(s.P256dh); err != nil || len(s.Auth) != 16 {
		return errKeys
	}
	return nil
}

// reserved: o que o netip nao da por privado mas tambem nao e a internet.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	// IPv6 que leva um IPv4 dentro (Teredo e 6to4) e documentacao.
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

var globalIPv6 = netip.MustParsePrefix("2000::/3")

func isPublic(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !globalIPv6.Contains(ip) {
		return false
	}
	for _, prefix := range reserved {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

// publicOnly corre depois do DNS e antes de cada ligacao: um nome que mude de
// IP a meio nao abre caminho para a rede interna.
func publicOnly(_, address string, _ syscall.RawConn) error {
	target, err := netip.ParseAddrPort(address)
	if err != nil || target.Port() != 443 || !isPublic(target.Addr()) {
		return errAddress
	}
	return nil
}

// publicHTTP so liga a enderecos publicos, sem proxy nem redirecionamentos.
func publicHTTP() *http.Client {
	return &http.Client{
		Timeout:       10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			DialContext:            (&net.Dialer{Timeout: 5 * time.Second, Control: publicOnly}).DialContext,
			TLSHandshakeTimeout:    5 * time.Second,
			ForceAttemptHTTP2:      true,
			MaxIdleConns:           4,
			IdleConnTimeout:        30 * time.Second,
			MaxResponseHeaderBytes: 16 << 10,
		},
	}
}
