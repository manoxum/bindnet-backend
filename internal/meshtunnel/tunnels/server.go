package tunnels

import (
	"fmt"
	"regexp"
	"strings"
)

const below = `(?:[a-z0-9-]+\.)*`

// split separa o que e igual nos dois nomes do que muda: loja, .local.com e .ana.bnet.com.
func (t Tunnel) split() (sub, here, there string) {
	sub = t.Domain
	for !strings.HasPrefix(t.Target, sub+".") && strings.Contains(sub, ".") {
		sub = sub[:strings.LastIndex(sub, ".")]
	}
	return sub, t.Domain[len(sub):], t.Target[len(sub):]
}

// serverName e a regex dos nomes do site, a variavel com o nome a pedir ao dono e, num
// nome local, as linhas que o trocam.
func serverName(tunnel Tunnel) (pattern, host, rules string) {
	if tunnel.Target == "" {
		return "~^" + exceptPattern(tunnel.Except) + below + regexp.QuoteMeta(tunnel.Domain) + "$", "$host", ""
	}
	sub, here, _ := tunnel.split()
	return fmt.Sprintf("~^%s(?<tunnel_name>%s%s)%s$", exceptPattern(tunnel.Except), below, regexp.QuoteMeta(sub), regexp.QuoteMeta(here)), "$tunnel_host", localRules(tunnel)
}

// localRules: o pedido segue com o nome que o dono conhece e o que ele redireciona volta.
// Um nome local pode mudar de dono, e o outro no nao pode deixar nada no navegador que dure
// mais do que isso ou chegue aos sites daqui: nem service worker, nem HSTS, nem cookies para
// todo o dominio.
func localRules(tunnel Tunnel) string {
	sub, here, there := tunnel.split()
	name := below + regexp.QuoteMeta(sub)
	return fmt.Sprintf(`    set $tunnel_host "${tunnel_name}%[1]s";
    if ($http_service_worker) { return 403; }
    proxy_hide_header Strict-Transport-Security;
    proxy_cookie_domain "~^(?!\.?%[2]s%[3]s$).*$" $host;
    proxy_redirect "~^https?://(%[2]s)%[4]s(/.*)?$" $scheme://$1%[5]s$2;
`, there, name, regexp.QuoteMeta(here), regexp.QuoteMeta(there), here)
}
