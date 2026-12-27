package api

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"bindnet/backend/internal/agentlink"
)

const (
	pairID  = "11111111-2222-4333-8444-555555555555"
	shareID = "0123456789abcdef0123456789abcdef"
)

var (
	sharedKey = strings.Repeat("ab", 32)
	entrance  = agentlink.KeysOf(sharedKey).Entrance
)

type stream struct {
	net.Conn
	from *bufio.Reader
}

func (s stream) Read(p []byte) (int, error) { return s.from.Read(p) }

// attach vai buscar a ligacao de um bilhete, como o programa.
func attach(t *testing.T, address, ticket string) net.Conn {
	conn, err := net.Dial("tcp", address)
	if err != nil {
		t.Error(err)
		return nil
	}
	_, _ = io.WriteString(conn, "GET /api/folders/stream/"+ticket+" HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: bindnet-folder\r\n\r\n")
	from := bufio.NewReader(conn)
	if answer, err := http.ReadResponse(from, nil); err != nil || answer.StatusCode != http.StatusSwitchingProtocols {
		t.Error("bilhete recusado", err)
	}
	return stream{conn, from}
}

// program faz de programa do computador: atende cada chamada com um eco.
func (s *side) program(ctx context.Context, t *testing.T) {
	tag, served := "", map[string]bool{}
	for ctx.Err() == nil {
		view, err := s.folders.WaitAgent(ctx, tag)
		if err != nil {
			return
		}
		tag = view.Tag
		for _, call := range view.Calls {
			if !served[call.Ticket] {
				served[call.Ticket] = true
				go func() {
					conn := attach(t, s.web.Listener.Addr().String(), call.Ticket)
					_, _ = io.Copy(conn, conn)
					conn.Close()
				}()
			}
		}
	}
}

func status(on bool) json.RawMessage {
	if !on {
		return json.RawMessage(`{"services":{}}`)
	}
	return json.RawMessage(`{"services":{"` + pairID + `":[{"kind":"p2p"}]}}`)
}
