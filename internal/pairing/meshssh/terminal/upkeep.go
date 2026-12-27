package terminal

import (
	"context"
	"errors"
	"time"

	"github.com/coder/websocket"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing/meshssh/supervise"
	"bindnet/backend/internal/pairing/meshssh/terminal/flow"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/store"
)

// supervise fecha o terminal quando a sessao do painel, o emparelhamento ou o
// modo da malha deixarem de o permitir.
func (v *visit) supervise(ctx context.Context, p model.Pairing) {
	reason := supervise.Until(ctx, func(ctx context.Context) (string, error) {
		if auth.SessionID(v.request, v.admin) == "" {
			return "session", nil
		}
		now, err := store.Get(ctx, v.DB, p.ID)
		if errors.Is(err, model.ErrNotFound) || err == nil && !now.Live(time.Now()) {
			return "pairing", nil
		}
		if err != nil {
			return "", err
		}
		if !v.CanReceive(ctx) {
			return "mode", nil
		}
		return "", nil
	})
	if reason != "" {
		v.end(because(reason))
	}
}

// read trata o que chega do browser ate ele fechar.
func (v *visit) read() {
	for {
		kind, data, err := v.conn.Read(context.Background())
		if err != nil {
			v.end(because("browser"))
			return
		}
		if err := v.take(kind, data); err != nil {
			v.end(because("protocol"))
			return
		}
	}
}

func (v *visit) take(kind websocket.MessageType, data []byte) error {
	if kind == websocket.MessageBinary {
		v.pulse.touch()
		return v.input.Put(data)
	}
	request, err := flow.Parse(data)
	if err != nil {
		return err
	}
	switch request.Type {
	case flow.TypeAck:
		return v.output.Ack(request.Bytes)
	case flow.TypeKeep:
		v.pulse.touch()
	case flow.TypeResize:
		// So o ultimo tamanho interessa.
		select {
		case <-v.resize:
		default:
		}
		v.resize <- request
	default:
		return errors.New("mensagem fora de tempo")
	}
	return nil
}

// follow aplica o tamanho da janela e confirma que os dois lados continuam vivos.
func (v *visit) follow(ctx context.Context, opened *shell) {
	ticker := time.NewTicker(pingEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case size := <-v.resize:
			_ = opened.session.WindowChange(size.Rows, size.Columns)
		case <-ticker.C:
			go v.probe(ctx, "browser", func(ctx context.Context) error { return v.conn.Ping(ctx) })
			go v.probe(ctx, "lost", func(context.Context) error {
				_, _, err := opened.client.SendRequest("keepalive@openssh.com", true, nil)
				return err
			})
		}
	}
}

// probe fecha a visita se um dos lados nao responder a tempo.
func (v *visit) probe(ctx context.Context, reason string, ask func(ctx context.Context) error) {
	// Sem herdar ctx: cancelar um ping fecha o WebSocket antes de o motivo chegar.
	limited, cancel := context.WithTimeout(context.Background(), sendLimit)
	defer cancel()
	answered := make(chan error, 1)
	go func() { answered <- ask(limited) }()
	select {
	case err := <-answered:
		if err == nil {
			return
		}
	case <-limited.Done():
	}
	if ctx.Err() == nil {
		v.end(because(reason))
	}
}
