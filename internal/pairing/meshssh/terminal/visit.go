package terminal

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing/meshssh/terminal/entry"
	"bindnet/backend/internal/pairing/meshssh/terminal/flow"
	"bindnet/backend/internal/platform/requestip"
)

const (
	firstMessageLimit = 10 * time.Second
	// Uma mensagem de 32 KB que nao sai neste tempo e uma ligacao morta.
	sendLimit = 45 * time.Second
	pingEvery = 20 * time.Second
)

// visit e um terminal aberto num browser.
type visit struct {
	*Service
	request *http.Request
	conn    *websocket.Conn
	user    string
	// end termina a visita; so conta o primeiro motivo (um *ending).
	end    context.CancelCauseFunc
	input  *flow.Input
	output *flow.Output
	pulse  pulse
	resize chan flow.Request
}

// open recebe o WebSocket. A sessao ja foi conferida por RequireSession.
func (s *Service) open(w http.ResponseWriter, r *http.Request) {
	if err := entry.FromPanel(r); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	user, _ := auth.SessionUser(r, s.admin)
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true, // a origem ja foi conferida, e com mais rigor, por FromPanel
		CompressionMode:    websocket.CompressionDisabled,
	})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(flow.MaxMessage)
	ctx, end := context.WithCancelCause(context.Background())
	v := &visit{Service: s, request: r, conn: conn, user: user, end: end, input: flow.NewInput(), resize: make(chan flow.Request, 1)}
	v.output = flow.NewOutput(ctx, v.sendBytes)
	v.finish(v.run(ctx))
}

// first espera pela mensagem de abertura e gasta o bilhete.
func (v *visit) first() (request flow.Request, pairing string, ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), firstMessageLimit)
	defer cancel()
	kind, data, err := v.conn.Read(ctx)
	if err != nil || kind != websocket.MessageText {
		return request, "", false
	}
	request, err = flow.Parse(data)
	if err != nil || request.Type != flow.TypeOpen {
		return request, "", false
	}
	pairing, ok = v.tickets.Redeem(request.Ticket, auth.SessionID(v.request, v.admin), time.Now())
	return request, pairing, ok
}

func (v *visit) sendBytes(data []byte) error { return v.send(websocket.MessageBinary, data) }

func (v *visit) notify(notice flow.Notice) {
	if data, err := json.Marshal(notice); err == nil {
		_ = v.send(websocket.MessageText, data)
	}
}

func (v *visit) send(kind websocket.MessageType, data []byte) error {
	// Contexto proprio: a biblioteca fecha a ligacao quando o contexto acaba, e o
	// motivo do fim ainda tem de chegar ao browser.
	ctx, cancel := context.WithTimeout(context.Background(), sendLimit)
	defer cancel()
	return v.conn.Write(ctx, kind, data)
}

// finish diz ao browser porque acabou e fecha.
func (v *visit) finish(why *ending) {
	v.end(why)
	v.notify(why.notice())
	_ = v.conn.Close(websocket.StatusNormalClosure, "")
}

func (v *visit) address() string { return requestip.ClientIP(v.request) }
