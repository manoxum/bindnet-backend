package restore

// O mesmo IP publico conta como a mesma rede: dois computadores atras do mesmo router, mesmo
// em redes diferentes. O endereco pergunta-se ao servidor STUN escolhido no painel.

import (
	"context"
	"crypto/rand"
	"net"
	"net/netip"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/punch"
	"bindnet/backend/internal/remotecontrol/stun"
)

const (
	keep    = time.Minute
	stunTry = 700 * time.Millisecond
)

// Observed e a origem que a ligacao mostrou mesmo: vazia se e a ponte dos contentores, que a esconde.
func Observed(source string) string {
	if media.Bridge(source) {
		return ""
	}
	return source
}

// SamePublic compara o endereco de quem pergunta com o deste computador. observed e o que a
// propria ligacao mostrou; claimed, o que o outro diz de si, so conta quando ela nao mostra
// nada (pelo gateway ou por um fio).
func SamePublic(observed, claimed, own string) bool {
	seen := observed
	if seen == "" {
		seen = claimed
	}
	a, errA := netip.ParseAddr(seen)
	b, errB := netip.ParseAddr(own)
	a, b = a.Unmap(), b.Unmap()
	return errA == nil && errB == nil && a == b && a.IsGlobalUnicast() && !a.IsPrivate()
}

// PublicIP guarda por pouco tempo o IP publico deste computador.
type PublicIP struct {
	// Server e o servidor STUN em uso ("" = desligado).
	Server func(context.Context) (string, error)

	mu    sync.Mutex
	at    time.Time
	value string
}

// Address devolve-o; "" se o STUN estiver desligado ou nao responder.
func (p *PublicIP) Address(ctx context.Context) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if time.Since(p.at) < keep {
		return p.value
	}
	p.value = ""
	if server, err := p.Server(ctx); err == nil && server != "" {
		p.value = ask(ctx, server)
	}
	p.at = time.Now()
	return p.value
}

// ask faz a pergunta do STUN, tres vezes no maximo.
func ask(ctx context.Context, server string) string {
	ctx, cancel := context.WithTimeout(ctx, 3*stunTry)
	defer cancel()
	servers, err := punch.Servers(ctx, server)
	if err != nil {
		return ""
	}
	conn, err := net.Dial("udp4", servers[0].String())
	if err != nil {
		return ""
	}
	defer conn.Close()
	var id [stun.IDSize]byte
	if _, err := rand.Read(id[:]); err != nil {
		return ""
	}
	packet := make([]byte, 1500)
	for range 3 {
		if _, err := conn.Write(stun.Query(id)); err != nil || conn.SetReadDeadline(time.Now().Add(stunTry)) != nil {
			return ""
		}
		if size, err := conn.Read(packet); err == nil {
			if found, ok := stun.Mapped(packet[:size], id[:]); ok {
				return found.Addr().Unmap().String()
			}
		}
	}
	return ""
}
