package terminal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"

	"bindnet/backend/internal/pairing/meshssh/terminal/flow"
)

func TestIdleWarnsAndCloses(t *testing.T) {
	ended := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		ctx, end := context.WithCancelCause(context.Background())
		v := &visit{Service: &Service{idle: 400 * time.Millisecond, warning: 200 * time.Millisecond}, conn: conn, end: end, input: flow.NewInput(), resize: make(chan flow.Request, 1)}
		v.output = flow.NewOutput(ctx, v.sendBytes)
		v.pulse.touch()
		go v.read()
		v.watchIdle(ctx)
		ended <- context.Cause(ctx).Error()
	}))
	defer server.Close()
	conn, _, err := websocket.Dial(context.Background(), server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	started := time.Now()
	for range 2 { // avisa, a pessoa responde, e volta a avisar
		_, data, err := conn.Read(context.Background())
		var notice flow.Notice
		if err != nil || json.Unmarshal(data, &notice) != nil || notice.Type != flow.TypeIdle {
			t.Fatalf("sem aviso: %v %s", err, data)
		}
		if time.Since(started) < 700*time.Millisecond {
			_ = conn.Write(context.Background(), websocket.MessageText, []byte(`{"type":"keep"}`))
		}
	}
	if reason := <-ended; reason != "idle" || time.Since(started) < 550*time.Millisecond {
		t.Errorf("fechou por %s ao fim de %v", reason, time.Since(started))
	}
}
