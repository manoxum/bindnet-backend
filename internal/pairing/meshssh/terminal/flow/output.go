package flow

import (
	"context"
	"errors"
	"sync"
)

const (
	// OutputWindow: bytes enviados e ainda nao desenhados pelo browser. Cheia,
	// deixa-se de ler do SSH, e a janela do SSH trava o programa no outro no.
	OutputWindow = 256 << 10
	// Menos do que isto nao vale uma mensagem quando ainda ha muito para enviar.
	smallestPiece = 4 << 10
)

// Output escreve a saida do terminal no browser, ao ritmo a que ele a desenha.
type Output struct {
	ctx  context.Context
	send func([]byte) error

	turn    sync.Mutex // stdout e stderr partilham o destino
	mu      sync.Mutex
	pending int
	room    chan struct{}
}

func NewOutput(ctx context.Context, send func([]byte) error) *Output {
	return &Output{ctx: ctx, send: send, room: make(chan struct{}, 1)}
}

func (o *Output) Write(data []byte) (int, error) {
	o.turn.Lock()
	defer o.turn.Unlock()
	sent := 0
	for sent < len(data) {
		size, err := o.reserve(len(data) - sent)
		if err != nil {
			return sent, err
		}
		if err := o.send(data[sent : sent+size]); err != nil {
			return sent, err
		}
		sent += size
	}
	return sent, nil
}

// reserve espera por espaco na janela e devolve quanto se pode enviar.
func (o *Output) reserve(want int) (int, error) {
	for {
		o.mu.Lock()
		free := OutputWindow - o.pending
		if free >= min(want, smallestPiece) {
			size := min(want, free)
			o.pending += size
			o.mu.Unlock()
			return size, nil
		}
		o.mu.Unlock()
		select {
		case <-o.room:
		case <-o.ctx.Done():
			return 0, o.ctx.Err()
		}
	}
}

// Ack regista o que o browser ja desenhou.
func (o *Output) Ack(bytes int) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if bytes < 1 || bytes > o.pending {
		return errors.New("confirmação de bytes que não foram enviados")
	}
	o.pending -= bytes
	select {
	case o.room <- struct{}{}:
	default:
	}
	return nil
}
