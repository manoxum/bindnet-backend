package meet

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
	helloWait = 5 * time.Second
	maxHello  = 4 << 10
)

// hello e a primeira coisa que cada lado diz. Wants: a pessoa deste lado tambem pediu.
type hello struct {
	reverse.Hello
	Wants bool `json:"wants,omitempty"`
}

type closer struct{ conn *punch.Conn }

func (c closer) Close() error { c.conn.Close(); return nil }

func exchange(ctx context.Context, conn *punch.Conn, mine hello, first bool) (peer hello, err error) {
	open := conn.Accept
	if first {
		open = conn.Open
	}
	stream, err := open(ctx)
	if err != nil {
		return peer, err
	}
	defer stream.Close()
	_ = stream.SetDeadline(time.Now().Add(helloWait))
	say := func() error { return json.NewEncoder(stream).Encode(mine) }
	hear := func() error { return json.NewDecoder(io.LimitReader(stream, maxHello)).Decode(&peer) }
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
