package access

import (
	"context"
	"net"
	"net/http"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/relay"
	"bindnet/backend/internal/pairing/store"
)

// Gate decide os pedidos que o nginx pergunta (auth_request) e os que este no
// repassa a favor de um par.
type Gate struct {
	*node.Node
	Relay *relay.Relay
	// Relayed conta os acessos aos servicos deste no feitos a favor de outros.
	Relayed  Ledger
	grants   grantCache
	arrivals arrivals
	holders  holders
}

// headerTLSName traz o nome com que a ligacao TLS foi aberta no nginx (SNI).
const headerTLSName = "X-Bindnet-TLS-Name"

// fromThisComputer: o endereco que o nginx viu e deste computador.
func fromThisComputer(r *http.Request) bool {
	ip := net.ParseIP(strings.TrimSpace(r.Header.Get(headerOriginalIP)))
	return ip != nil && netaddr.IsHostOwn(ip)
}

// openedForPairedNodes: a ligacao foi aberta com o nome do canal direto, que
// so os outros nos usam (o agente traz por ele os celulares, e chega ao nginx
// com o endereco deste computador). Seja qual for o site pedido la dentro,
// conta como pedido de fora: precisa do token do emparelhamento.
func openedForPairedNodes(r *http.Request) bool {
	name := strings.TrimSuffix(strings.TrimSpace(r.Header.Get(headerTLSName)), ".")
	return strings.EqualFold(name, netaddr.DirectDomain)
}

// headerOriginalPort traz a porta de onde o nginx viu chegar a ligacao.
const headerOriginalPort = "X-Original-Port"

// tunnelled: o pedido veio por dentro de um fio que o outro no abriu pelo gateway
// (ver ways.Tunnels). Sem isto passava por internet direta quando ela existe.
// from e o endereco de onde o nginx a viu chegar. Devolve o meio do fio, ou "".
func (s *Gate) tunnelled(r *http.Request, from string) string {
	return s.Tunnels.Medium(from, r.Header.Get(headerOriginalPort))
}

// O nginx pergunta aqui (auth_request) se um pedido a um servico exposto
// na malha, ou ao gateway, pode passar. Passa quando:
//   - vem deste proprio computador (o browser local, o gateway deste no a
//     reencaminhar para o site exposto, conectores locais como o Pangolin);
//     pedidos que entraram pelo gateway, ou pelo canal dos emparelhados
//     (ver openedForPairedNodes), nunca contam como locais;
//   - traz o token de um emparelhamento ativo, preso a sua ligacao (ver
//     credential.go), dentro da validade, que oferece esse nome ao outro no. Se o pedido diz ser a favor de um terceiro
//     (X-Bindnet-Relay-For), o nome tem de estar marcado para repartilhar.
// Os vizinhos na mesma rede, sem emparelhamento, ficam de fora.

const (
	headerOriginalHost = "X-Original-Host"
	headerOriginalIP   = "X-Original-IP"
	headerViaGateway   = "X-Bindnet-Via-Gateway"
	headerEntrance     = "X-Bindnet-Entrance"
	// Nome pedido por quem entra pelo canal direto ou pelo gateway.
	headerRequestedHost = "X-Bindnet-Host"
)

// Authorize decide um pedido do nginx.
func (s *Gate) Authorize(ctx context.Context, r *http.Request) bool {
	_, allowed := s.Admit(ctx, r)
	return allowed
}

// Admit faz o mesmo e diz o que autorizou, para se voltar a conferir (ver held.go).
// Um pedido deste computador nao pertence a nenhum emparelhamento.
func (s *Gate) Admit(ctx context.Context, r *http.Request) (Held, bool) {
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(r.Header.Get(headerOriginalHost)), "."))
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	// O que chega por dentro de um fio traz o endereco deste computador, mas e de outro no.
	inside := s.tunnelled(r, r.Header.Get(headerOriginalIP)) != ""
	if r.Header.Get(headerViaGateway) == "" && fromThisComputer(r) && !inside && !openedForPairedNodes(r) {
		return Held{}, true
	}
	// Malha sem envio (so a receber, ou desligada): os outros Bindnets
	// deixam de usar os servicos deste no, mesmo com emparelhamento valido.
	if !s.MeshMode(ctx).CanSend() {
		return Held{}, false
	}
	shown, ok := shownBy(r)
	if !ok || host == "" {
		return Held{}, false
	}
	id := shown.id
	now := time.Now()
	medium := s.mediumFor(ctx, r, shown)
	origin := relayOrigin(r)
	held := Held{ID: id, Host: host, Medium: medium, Origin: origin}
	key := shown.key() + "|" + host + "|" + medium + "|" + origin
	if allowed, ok := s.Auth.Get(key, now); ok {
		s.Relayed.count(allowed, id, host, origin, now)
		return held, allowed
	}
	version := s.Auth.Version()
	allowed := false
	if p, err := store.Get(ctx, s.DB, id); err == nil && p.Live(now) && p.SharedKey != "" {
		allowed = s.proves(ctx, p, shown) && s.Offers(ctx, p, host) && s.accepts(ctx, id, medium) && (origin == "" || s.relayable(ctx, p, host, origin))
	}
	s.Auth.Put(key, allowed, now, version)
	s.Relayed.count(allowed, id, host, origin, now)
	return held, allowed
}
