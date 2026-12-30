package tracecapture

import (
	"context"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"

	"bindnet/backend/internal/platform/requestip"
	"bindnet/backend/internal/trace"
)

// origin e quem fez o pedido em curso; vai no contexto ate a auditoria.
type origin struct {
	ip, agent, pairing, channel string
	// audited: ja ha uma linha com nome proprio, a generica nao se repete.
	audited atomic.Bool
}

type originKey struct{}

var (
	pairingPath = regexp.MustCompile(`^/api/mesh/pairings?/([0-9a-fA-F-]{36})(?:/|$)`)
	notWord     = regexp.MustCompile(`[^a-z0-9_]+`)
)

func originOf(r *http.Request, pattern string) *origin {
	o := &origin{ip: requestip.ClientIP(r), agent: r.UserAgent(), channel: channel(pattern, r.URL.Path)}
	if found := pairingPath.FindStringSubmatch(r.URL.Path); found != nil {
		o.pairing = found[1]
	}
	return o
}

func originFrom(ctx context.Context) *origin {
	o, _ := ctx.Value(originKey{}).(*origin)
	return o
}

// word torna um nome aceitavel para o rasto (minusculas, numeros e _).
func word(value, fallback string) string {
	value = strings.Trim(notWord.ReplaceAllString(strings.ToLower(value), "_"), "_")
	if value == "" || value[0] < 'a' || value[0] > 'z' {
		return fallback
	}
	return value[:min(len(value), 40)]
}

// channel e o primeiro nome do caminho: files, backup, ssh, folders...
func channel(pattern, path string) string {
	if _, found, ok := strings.Cut(pattern, " "); ok {
		path = found
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) > 0 && parts[0] == "api" {
		parts = parts[1:]
	}
	if len(parts) > 0 && parts[0] == "mesh" {
		parts = parts[1:]
		if len(parts) > 2 && (parts[0] == "pairing" || parts[0] == "pairings") {
			parts = parts[2:]
		}
	}
	if len(parts) == 0 {
		return "web"
	}
	return word(parts[0], "web")
}

// system tira do User-Agent o sistema de quem pede.
func system(agent string) string {
	for _, one := range []struct{ mark, name string }{{"Android", "Android"}, {"iPhone", "iOS"}, {"iPad", "iOS"},
		{"Windows", "Windows"}, {"Mac OS", "macOS"}, {"Linux", "Linux"}} {
		if strings.Contains(agent, one.mark) {
			return one.name
		}
	}
	return ""
}

// objectKeys: o primeiro que houver nos detalhes diz sobre o que foi a accao.
var objectKeys = []string{"name", "domain", "hostname", "file", "folder", "app", "site", "server", "mac", "id", "ref", "code_id", "path"}

// Audit copia para o rasto o que a auditoria do painel regista.
func (c *Collector) Audit(ctx context.Context, event, username string, details map[string]any) {
	e := trace.Event{Channel: "panel", Action: word(event, "action"), Direction: trace.Local, Actor: username, Result: "ok",
		Details: map[string]any{}}
	if strings.Contains(e.Action, "refused") {
		e.Result = "refused"
	}
	for key, value := range details {
		// O codigo de um voucher vale dinheiro: nao se guarda.
		if key == "code" {
			continue
		}
		if s, ok := value.(string); ok {
			s, _, _ = strings.Cut(s, "?")
			value = s
		}
		e.Details[key] = value
	}
	if section, ok := e.Details["section"].(string); ok {
		e.Channel = word(section, e.Channel)
	}
	for _, key := range objectKeys {
		if value, ok := e.Details[key].(string); ok && value != "" {
			e.Object = value
			break
		}
	}
	if size, ok := e.Details["size"].(int64); ok {
		e.Size = size
	}
	if _, err := net.ParseMAC(username); err == nil {
		e.MAC, e.Direction = username, trace.In
	}
	if strings.HasPrefix(username, "integration:") || e.Action == "file_uploaded" {
		e.Direction = trace.In
	}
	e.BackupRef = trace.RefFrom(ctx)
	if o := originFrom(ctx); o != nil {
		o.audited.Store(true)
		e.IP, e.PairingID, e.OS = o.ip, o.pairing, system(o.agent)
		if e.Channel == "panel" {
			e.Channel = o.channel
		}
		if o.agent != "" {
			e.Details["agent"] = o.agent
		}
	}
	c.Add(e)
}
