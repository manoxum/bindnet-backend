package reverse

import (
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"
)

// Uma ligacao em espera leva um octeto de cada vez ate ser usada: quem a abriu manda
// Alive de tempos a tempos; este no manda Go e comeca logo a falar; o outro responde
// Ready antes do primeiro octeto do canal direto. Nao custa nenhuma volta a mais.
const (
	Alive byte = 0
	Ready byte = 1
	Go    byte = 1
	// Every: de quanto em quanto tempo se diz que a ligacao esta viva.
	Every = 15 * time.Second
	// maxParked por emparelhamento: o outro no nao pode encher este.
	maxParked = 8
	// recent: entre gastar a ultima e chegar a seguinte, o caminho continua a contar.
	recent = 10 * time.Second
	// refill: quanto um pedido espera pela ligacao seguinte.
	refill = 1300 * time.Millisecond
)

// Prazos variaveis so para os testes.
var (
	silence = 40 * time.Second
	answer  = 2 * time.Second
)

// ErrNone: agora nao ha ligacao aberta pelo outro no; nada chegou a sair.
var ErrNone = errors.New("o outro Bindnet não tem nenhuma ligação aberta até este")

// Parked e uma ligacao em espera; depois de usada e um fio de bytes.
type Parked struct {
	io.ReadWriteCloser
	watch *time.Timer
	ready chan struct{} // fecha-se quando o outro lado atendeu ou a ligacao morreu
	once  sync.Once
	gone  func()
	taken atomic.Bool
	err   error
}

// Read espera que o outro lado atenda.
func (p *Parked) Read(b []byte) (int, error) {
	<-p.ready
	if p.err != nil {
		return 0, p.err
	}
	return p.ReadWriteCloser.Read(b)
}

// Close fecha uma so vez, tambem quando o temporizador ja a fechou.
func (p *Parked) Close() error {
	p.once.Do(func() {
		p.watch.Stop()
		_ = p.ReadWriteCloser.Close()
		p.gone()
	})
	return nil
}

// listen le os sinais de vida ate o outro lado atender.
func (p *Parked) listen() {
	defer close(p.ready)
	for one := make([]byte, 1); ; {
		if _, err := io.ReadFull(p.ReadWriteCloser, one); err != nil {
			p.err = err
			p.Close()
			return
		}
		if one[0] == Ready && p.taken.Load() {
			p.watch.Stop()
			return
		}
		if one[0] != Alive {
			p.err = ErrNone // fala antes de tempo: nao e quem devia ser
			p.Close()
			return
		}
		p.watch.Reset(silence)
		if p.taken.Load() {
			p.watch.Reset(answer)
		}
	}
}
