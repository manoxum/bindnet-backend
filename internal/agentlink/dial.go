// Package agentlink e como o backend fala com o agente deste computador, que
// vive na sessao da pessoa e escuta na ponte «proxy»: leva-lhe as ligacoes dos
// outros nos pelo gateway e pede-lhe ligacoes aos servicos deles pela internet
// direta. O backend so ve bytes ja cifrados.
package agentlink

import (
	"bindnet/backend/internal/platform/config"
	"context"
	"io"
	"net"
	"time"
)

// Address e o agente visto do contentor (o computador na ponte «proxy»).
// Variavel so para os testes.
var Address = config.HostAddress() + ":8533"

// O agente le isto antes do aperto de mao: a ligacao veio da internet, e ele
// atende (Answer) ou e ele quem fala primeiro ao no indicado (Call).
const (
	Answer = "BNGW\x00"
	Call   = "BNGW\x01"
)

// Dial liga ao agente e diz-lhe ao que vem.
func Dial(ctx context.Context, preamble string) (net.Conn, error) {
	conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", Address)
	if err != nil {
		return nil, err
	}
	if _, err := io.WriteString(conn, preamble); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}
