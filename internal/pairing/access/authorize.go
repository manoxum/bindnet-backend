package access

import (
	"context"
	"crypto/subtle"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"
)

// O nginx pergunta aqui (auth_request) se um pedido a um servico exposto
// na malha, ou ao gateway, pode passar. Passa quando:
//   - vem deste proprio computador (o browser local, o gateway deste no a
//     reencaminhar para o site exposto, conectores locais como o Pangolin);
//     pedidos que entraram pelo gateway nunca contam como locais;
//   - traz o token de um emparelhamento ativo, dentro da validade, que
//     oferece esse nome ao outro no.
// Os vizinhos na mesma rede, sem emparelhamento, ficam de fora.

const (
	headerOriginalHost = "X-Original-Host"
	headerOriginalIP   = "X-Original-IP"
	headerViaGateway   = "X-Bindnet-Via-Gateway"
	headerEntrance     = "X-Bindnet-Entrance"
)

// mediumOf diz por que meio chegou o pedido; "" quando veio do proprio
// computador: e o agente, que ja so abre os canais aceites.
func mediumOf(r *http.Request) string {
	entrance := r.Header.Get(headerEntrance)
	if entrance == media.Gateway || entrance == "" && r.Header.Get(headerViaGateway) != "" {
		return media.Gateway
	}
	address := strings.TrimSpace(r.Header.Get(headerOriginalIP))
	if ip := net.ParseIP(address); ip != nil && netaddr.IsHostOwn(ip) {
		return ""
	}
	return media.Of(address)
}

// accepts: o dono deixa usar os servicos por este meio.
func (s *Gate) accepts(ctx context.Context, id, medium string) bool {
	rules, err := media.Get(ctx, s.DB, id)
	return err == nil && (medium == "" || slices.Contains(rules.Services, medium))
}

// authorize decide um pedido do nginx.
func (s *Gate) Authorize(ctx context.Context, r *http.Request) bool {
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(r.Header.Get(headerOriginalHost)), "."))
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if r.Header.Get(headerViaGateway) == "" {
		if ip := net.ParseIP(strings.TrimSpace(r.Header.Get(headerOriginalIP))); ip != nil && netaddr.IsHostOwn(ip) {
			return true
		}
	}
	// Malha sem envio (so a receber, ou desligada): os outros Bindnets
	// deixam de usar os servicos deste no, mesmo com emparelhamento valido.
	if !s.MeshMode(ctx).CanSend() {
		return false
	}
	token := strings.TrimSpace(r.Header.Get(signing.HeaderToken))
	id, _, ok := strings.Cut(token, ".")
	if !ok || host == "" || !protocol.UUIDPattern.MatchString(id) {
		return false
	}
	now := time.Now()
	medium := mediumOf(r)
	key := token + "|" + host + "|" + medium
	if allowed, ok := s.Auth.Get(key, now); ok {
		return allowed
	}
	allowed := false
	if p, err := store.Get(ctx, s.DB, id); err == nil && p.Live(now) && p.SharedKey != "" {
		allowed = subtle.ConstantTimeCompare([]byte(signing.Token(p.ID, p.SharedKey)), []byte(token)) == 1 && s.Offers(ctx, p, host) && s.accepts(ctx, id, medium)
	}
	s.Auth.Put(key, allowed, now)
	return allowed
}
