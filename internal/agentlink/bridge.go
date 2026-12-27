package agentlink

import (
	"context"
	"io"
	"net/http"
	"sync"
	"time"
)

const (
	// Upgrade e o protocolo entre os dois backends quando so levam bytes.
	Upgrade = "bindnet-agent"
	// recheck: em quanto tempo acaba uma ligacao que deixou de ser aceite.
	recheck = 2 * time.Second
)

// Bridges sao as ligacoes entre agentes que passam agora por este backend.
type Bridges struct {
	mu   sync.Mutex
	open map[string]*bridge
}

type bridge struct{ close func() }

// Has diz se ha uma ligacao com esta chave.
func (b *Bridges) Has(key string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.open[key] != nil
}

// Carry copia nos dois sentidos ate um lado fechar ou valid dizer que acabou.
// Uma ligacao nova com a mesma chave (no e sentido) substitui a anterior; com
// uma em cada sentido, os agentes ficam so com uma.
func (b *Bridges) Carry(parent context.Context, key string, agent, peer io.ReadWriteCloser, valid func(context.Context) bool) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	mine := &bridge{cancel}
	b.mu.Lock()
	previous := b.open[key]
	if b.open == nil {
		b.open = map[string]*bridge{}
	}
	b.open[key] = mine
	b.mu.Unlock()
	if previous != nil {
		previous.close()
	}
	defer func() {
		b.mu.Lock()
		if b.open[key] == mine {
			delete(b.open, key)
		}
		b.mu.Unlock()
	}()
	go func() { _, _ = io.Copy(agent, peer); cancel() }()
	go func() { _, _ = io.Copy(peer, agent); cancel() }()
	for {
		select {
		case <-ctx.Done():
			agent.Close()
			peer.Close()
			return
		case <-time.After(recheck):
			if !valid(ctx) {
				cancel()
			}
		}
	}
}

// Switch muda de protocolo num pedido ja conferido do outro no; depois disto
// so passam bytes.
func Switch(w http.ResponseWriter) (io.ReadWriteCloser, error) { return SwitchTo(w, Upgrade) }

// SwitchTo faz o mesmo com outro protocolo.
func SwitchTo(w http.ResponseWriter, name string) (io.ReadWriteCloser, error) {
	conn, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	if _, err := io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: "+name+"\r\nConnection: Upgrade\r\n\r\n"); err != nil {
		conn.Close()
		return nil, err
	}
	return struct {
		io.Reader
		io.WriteCloser
	}{buffered.Reader, conn}, nil
}
