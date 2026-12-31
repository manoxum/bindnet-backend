// Package greet e a apresentacao de uma ligacao pela internet direta: o primeiro que cada
// lado diz por ela.
package greet

import (
	"context"
	"encoding/json"
	"io"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/punch"
	"bindnet/backend/internal/pairing/reverse"
)

const (
	// Wait e o que a apresentacao pode durar.
	Wait = 5 * time.Second
	max  = 4 << 10
)

// Hello e a primeira coisa que cada lado diz. Wants: a pessoa deste lado tambem pediu.
type Hello struct {
	reverse.Hello
	Wants bool `json:"wants,omitempty"`
	// Phone: e um telefone. So pede; nao recebe pedidos nem se prova pelo TLS.
	Phone bool `json:"phone,omitempty"`
}

// Exchange troca as duas apresentacoes; first e quem abre o fio.
func Exchange(ctx context.Context, conn *punch.Conn, mine Hello, first bool) (peer Hello, err error) {
	open := conn.Accept
	if first {
		open = conn.Open
	}
	stream, err := open(ctx)
	if err != nil {
		return peer, err
	}
	defer stream.Close()
	_ = stream.SetDeadline(time.Now().Add(Wait))
	say := func() error { return json.NewEncoder(stream).Encode(mine) }
	hear := func() error { return json.NewDecoder(io.LimitReader(stream, max)).Decode(&peer) }
	steps := []func() error{hear, say}
	if first {
		steps = []func() error{say, hear}
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return peer, err
		}
	}
	if !protocol.FingerprintPattern.MatchString(peer.Fingerprint) {
		return peer, model.ErrNotFound
	}
	peer.NodeName = model.CleanName(peer.NodeName)
	return peer, nil
}
