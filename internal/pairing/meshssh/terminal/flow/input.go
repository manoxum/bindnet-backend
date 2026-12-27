package flow

import (
	"context"
	"errors"
	"io"
	"sync"
)

const (
	// InputWindow: bytes escritos pela pessoa e ainda nao entregues ao SSH. O
	// browser para a metade (inputWindow em connection.ts) e guarda o resto.
	InputWindow = 256 << 10
	takenStep   = 16 << 10
)

// Input separa quem le do browser de quem escreve no SSH. Se fosse o mesmo, uma
// colagem grande prendia a leitura das confirmacoes e os dois lados bloqueavam.
type Input struct {
	mu      sync.Mutex
	waiting []byte
	size    int
	ready   chan struct{}
}

func NewInput() *Input { return &Input{ready: make(chan struct{}, 1)} }

// Put junta o que a pessoa escreveu; nunca espera.
func (i *Input) Put(data []byte) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.size+len(data) > InputWindow {
		return errors.New("o browser enviou mais do que a ligação aceita")
	}
	i.waiting = append(i.waiting, data...)
	i.size += len(data)
	select {
	case i.ready <- struct{}{}:
	default:
	}
	return nil
}

// Run entrega ao SSH pela ordem de chegada e avisa taken do que ja la esta.
func (i *Input) Run(ctx context.Context, to io.Writer, taken func(bytes int)) error {
	unreported := 0
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-i.ready:
		}
		i.mu.Lock()
		batch := i.waiting
		i.waiting = nil
		i.mu.Unlock()
		for len(batch) > 0 {
			piece := batch[:min(len(batch), takenStep)]
			if _, err := to.Write(piece); err != nil {
				return err
			}
			batch = batch[len(piece):]
			i.mu.Lock()
			i.size -= len(piece)
			i.mu.Unlock()
			if unreported += len(piece); unreported >= takenStep {
				taken(unreported)
				unreported = 0
			}
		}
	}
}
