package routerconn

import (
	"errors"
	"net"
	"regexp"
)

var macPattern = regexp.MustCompile(`^[0-9a-fA-F]{2}(:[0-9a-fA-F]{2}){5}$`)

// ValidateMAC só aceita o formato "aa:bb:cc:dd:ee:ff" - nunca uma string livre a ir para o router.
func ValidateMAC(mac string) (string, error) {
	if !macPattern.MatchString(mac) {
		return "", errors.New("endereço MAC inválido")
	}
	return normalizeMAC(mac), nil
}

func normalizeMAC(mac string) string {
	out := make([]byte, 0, len(mac))
	for i := 0; i < len(mac); i++ {
		c := mac[i]
		if c >= 'A' && c <= 'F' {
			c += 'a' - 'A'
		}
		out = append(out, c)
	}
	return string(out)
}

// ValidateIP só aceita um endereço IPv4 ou IPv6 já resolvido - nunca um nome a resolver.
func ValidateIP(ip string) (string, error) {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return "", errors.New("endereço IP inválido")
	}
	return parsed.String(), nil
}

// validateHost aceita um endereço IP ou um nome de máquina simples da rede local.
func validateHost(host string) error {
	if host == "" {
		return errors.New("endereço do router em falta")
	}
	if net.ParseIP(host) != nil {
		return nil
	}
	matched, _ := regexp.MatchString(`^[A-Za-z0-9][A-Za-z0-9.-]{0,63}$`, host)
	if !matched {
		return errors.New("endereço do router inválido")
	}
	return nil
}
