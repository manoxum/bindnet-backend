package live_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"bindnet/backend/internal/pairing/meshssh/terminal/flow"
)

// screen junta o que o terminal mostra e as mensagens de controle.
type screen struct {
	t       *testing.T
	conn    *websocket.Conn
	mu      sync.Mutex
	text    bytes.Buffer
	total   int
	notices []flow.Notice
	mute    bool // nao confirma o que recebe, como um browser preso
}

func (s *screen) listen() {
	for {
		kind, data, err := s.conn.Read(context.Background())
		if err != nil {
			return
		}
		s.mu.Lock()
		mute := s.mute
		if kind == websocket.MessageBinary {
			s.total += len(data)
			s.text.Write(data)
		} else {
			var notice flow.Notice
			_ = json.Unmarshal(data, &notice)
			s.notices = append(s.notices, notice)
		}
		s.mu.Unlock()
		if kind == websocket.MessageBinary && !mute {
			s.control(flow.Request{Type: flow.TypeAck, Bytes: len(data)})
		}
	}
}

func (s *screen) control(request flow.Request) {
	data, _ := json.Marshal(request)
	_ = s.conn.Write(context.Background(), websocket.MessageText, data)
}

func (s *screen) write(text string) {
	_ = s.conn.Write(context.Background(), websocket.MessageBinary, []byte(text))
}

func (s *screen) notice(kind string) flow.Notice {
	s.t.Helper()
	var found flow.Notice
	s.until("mensagem "+kind, func() bool {
		for _, n := range s.notices {
			if n.Type == kind {
				found = n
				return true
			}
		}
		return false
	})
	return found
}

func (s *screen) until(what string, done func() bool) {
	s.t.Helper()
	for deadline := time.Now().Add(12 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		s.mu.Lock()
		ok := done()
		s.mu.Unlock()
		if ok {
			return
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tail := s.text.String()
	s.t.Fatalf("sem %s; mensagens %+v; ecra %q", what, s.notices, tail[max(0, len(tail)-300):])
}

func (s *screen) sees(text string) {
	s.t.Helper()
	s.until(text, func() bool { return strings.Contains(s.text.String(), text) })
}

func (s *screen) ready() *screen {
	s.t.Helper()
	s.notice(flow.TypeReady)
	return s
}
