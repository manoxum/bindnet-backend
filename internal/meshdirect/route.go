package meshdirect

import (
	"context"
	"net"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing"
)

// Dial abre um fio de bytes, pelo agente, ate ao canal direto do outro no. Por
// dentro vai o TLS dos dois nos (ver pairing/sealed): o agente so ve bytes cifrados.
func (s *Service) Dial(ctx context.Context, p pairing.Pairing) (net.Conn, error) {
	if !s.Available(ctx, p) {
		return nil, pairing.ErrNoDirect
	}
	return agentlink.Open(ctx, agentlink.KeysOf(p.SharedKey))
}
