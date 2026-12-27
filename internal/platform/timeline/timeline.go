// Package timeline define as janelas dos graficos de historico do painel e
// a granularidade com que esses historicos se guardam.
package timeline

import "time"

const (
	// Bucket e o intervalo que cada linha guardada resume.
	Bucket = 5 * time.Minute
	// Retention cobre a maior janela (7 dias) com um dia de folga.
	Retention = 8 * 24 * time.Hour
)

// Window sao Points intervalos seguidos de duracao Step; o ultimo e o que
// esta a decorrer.
type Window struct {
	Start  time.Time
	Step   time.Duration
	Points int
}

var ranges = map[string]Window{
	"1h":  {Step: Bucket, Points: 12},
	"24h": {Step: 30 * time.Minute, Points: 48},
	"7d":  {Step: 3 * time.Hour, Points: 56},
}

// Parse le o parametro ?range= das rotas; vazio equivale a 24h.
func Parse(name string, now time.Time) (Window, bool) {
	if name == "" {
		name = "24h"
	}
	w, ok := ranges[name]
	w.Start = now.UTC().Truncate(w.Step).Add(-time.Duration(w.Points-1) * w.Step)
	return w, ok
}

// Last e o inicio do ultimo intervalo.
func (w Window) Last() time.Time { return w.Start.Add(time.Duration(w.Points-1) * w.Step) }

// StepSeconds e a duracao de cada intervalo em segundos.
func (w Window) StepSeconds() int { return int(w.Step.Seconds()) }

// BucketStart e o inicio do intervalo guardado a que t pertence.
func BucketStart(t time.Time) time.Time { return t.UTC().Truncate(Bucket) }

// Expired e o instante antes do qual o historico ja nao se guarda.
func Expired(now time.Time) time.Time { return now.UTC().Add(-Retention) }
