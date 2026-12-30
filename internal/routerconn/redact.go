package routerconn

import "strings"

// redact troca a senha por "***" em qualquer texto antes de ir para um log
// ou um erro devolvido - a senha do router nunca aparece fora deste pacote.
func redact(text, password string) string {
	if password == "" {
		return text
	}
	return strings.ReplaceAll(text, password, "***")
}
