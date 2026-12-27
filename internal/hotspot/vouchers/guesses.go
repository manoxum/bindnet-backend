package vouchers

import (
	"fmt"
	"sync"
	"time"
)

const (
	// maxWrongPerDevice: quem se engana a escrever o codigo nao chega aqui.
	maxWrongPerDevice = 5
	// maxWrongOverall trava quem troca de dispositivo (ou de endereco) a cada tentativa.
	maxWrongOverall = 40
	guessWindow     = 10 * time.Minute
)

// ErrTooManyGuesses conta como codigo invalido para quem ja trata ErrInvalid.
var ErrTooManyGuesses = fmt.Errorf("%w: muitas tentativas erradas, aguarde dez minutos", ErrInvalid)

type wrongGuesses struct {
	since time.Time
	count int
}

func (w *wrongGuesses) add(now time.Time) {
	if now.Sub(w.since) >= guessWindow {
		w.since, w.count = now, 0
	}
	w.count++
}

func (w wrongGuesses) over(limit int, now time.Time) bool {
	return now.Sub(w.since) < guessWindow && w.count >= limit
}

// Guesses trava a adivinhacao de codigos de voucher no portal. Em memoria: um
// reinicio do backend limpa a contagem, o que nao ajuda quem adivinha.
type Guesses struct {
	mu       sync.Mutex
	byDevice map[string]*wrongGuesses
	overall  wrongGuesses
}

// Blocked diz se este dispositivo (ou toda a gente) ja errou vezes demais.
func (g *Guesses) Blocked(mac string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	device := g.byDevice[mac]
	return g.overall.over(maxWrongOverall, now) || (device != nil && device.over(maxWrongPerDevice, now))
}

// Wrong conta um codigo que nao existia ou ja estava usado.
func (g *Guesses) Wrong(mac string, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for key, device := range g.byDevice {
		if now.Sub(device.since) >= guessWindow {
			delete(g.byDevice, key)
		}
	}
	if g.byDevice == nil {
		g.byDevice = map[string]*wrongGuesses{}
	}
	if g.byDevice[mac] == nil {
		g.byDevice[mac] = &wrongGuesses{}
	}
	g.byDevice[mac].add(now)
	g.overall.add(now)
}
