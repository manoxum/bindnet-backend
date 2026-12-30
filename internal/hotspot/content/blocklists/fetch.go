package blocklists

import (
	"bufio"
	"net"
	"net/http"
	"strings"
	"time"
)

func splitSourceURLs(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' || r == ' ' })
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// downloadLimit cobre a leitura toda, que anda ao passo da gravacao na base.
const downloadLimit = 10 * time.Minute

// fetchHostsDomains baixa e faz o parse de uma lista em formato hosts
// ("0.0.0.0 dominio" / "127.0.0.1 dominio") ou lista simples de
// dominios, um por linha. Ignora comentarios (#), IPs, localhost e
// entradas invalidas. Entrega cada dominio a add sem guardar a lista.
func fetchHostsDomains(url string, add func(string) error) error {
	client := &http.Client{Timeout: downloadLimit}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &fetchError{url: url, status: resp.StatusCode}
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		if domain := parseHostsLine(scanner.Text()); domain != "" {
			if err := add(domain); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

func parseHostsLine(line string) string {
	line = strings.TrimSpace(line)
	if idx := strings.IndexByte(line, '#'); idx >= 0 {
		line = strings.TrimSpace(line[:idx])
	}
	if line == "" {
		return ""
	}
	fields := strings.Fields(line)
	// "0.0.0.0 dominio" / "127.0.0.1 dominio": pega o segundo campo.
	// Lista simples: um dominio no primeiro campo.
	candidate := fields[0]
	if len(fields) >= 2 && net.ParseIP(fields[0]) != nil {
		candidate = fields[1]
	}
	candidate = strings.ToLower(strings.TrimSuffix(candidate, "."))
	if candidate == "" || candidate == "localhost" || net.ParseIP(candidate) != nil {
		return ""
	}
	if strings.ContainsAny(candidate, " /") || !strings.Contains(candidate, ".") {
		return ""
	}
	return candidate
}

type fetchError struct {
	url    string
	status int
}

func (e *fetchError) Error() string {
	return "falha ao baixar " + e.url + ": HTTP " + http.StatusText(e.status)
}
