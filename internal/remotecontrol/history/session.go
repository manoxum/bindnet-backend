// Package history guarda quem viu ou controlou o ecra de quem, quando, o que usou
// e por que canal (docs/SoT/remote-control.md, «Historico de sessoes»). Le so o
// estado que o agente ja conta ao painel: nada disto passa pelo caminho da imagem
// ou do controle, e nunca ha conteudo.
package history

import (
	"crypto/rand"
	"fmt"
	"slices"
	"time"
)

const (
	// Grace: uma falha da rede, ou uma pausa, mais curta do que isto continua a
	// mesma sessao.
	Grace = 5 * time.Minute
	// silence: o agente fala pelo menos a cada 10 s. Calado ha mais do que isto,
	// ja nao se sabe a que horas a sessao parou.
	silence = 15 * time.Second
	// maxChannels limita as trocas de canal guardadas numa sessao.
	maxChannels = 40
)

// Channel e o canal que a sessao passou a usar a partir de At.
type Channel struct {
	Medium string    `json:"medium"`
	At     time.Time `json:"at"`
}

// Estados de uma sessao na lista.
const (
	StateLive   = "live"
	StatePaused = "paused" // parada ha pouco: pode continuar
	StateEnded  = "ended"
)

// Session e uma linha do historico.
type Session struct {
	ID        string     `json:"id"`
	Pairing   string     `json:"pairingId"`
	Name      string     `json:"name"`
	Mobile    bool       `json:"mobile"`
	Kind      string     `json:"kind"`
	Direction string     `json:"direction"`
	Uses      []string   `json:"uses"`
	Channels  []Channel  `json:"channels"`
	StartedAt time.Time  `json:"startedAt"`
	LastSeen  time.Time  `json:"lastSeenAt"`
	EndedAt   *time.Time `json:"endedAt,omitempty"`
	// Approximate: o programa caiu, e EndedAt e a ultima vez que se soube dela.
	Approximate bool   `json:"approximate"`
	State       string `json:"state"`

	idle  bool // o agente disse que parou
	saved time.Time
}

func newSession(a Activity, now time.Time) *Session {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	raw[6], raw[8] = raw[6]&0x0f|0x40, raw[8]&0x3f|0x80
	id := fmt.Sprintf("%x-%x-%x-%x-%x", raw[:4], raw[4:6], raw[6:8], raw[8:10], raw[10:])
	s := &Session{ID: id, Pairing: a.Pairing, Kind: a.Kind, Direction: a.Direction, Uses: []string{}, Channels: []Channel{}, StartedAt: now}
	s.use(a, now)
	return s
}

// use regista que esta em uso agora; devolve se ha algo novo para guardar.
func (s *Session) use(a Activity, now time.Time) bool {
	changed := false
	for _, use := range a.Uses {
		if !slices.Contains(s.Uses, use) {
			s.Uses, changed = append(s.Uses, use), true
		}
	}
	if a.Medium != "" && (len(s.Channels) == 0 || s.Channels[len(s.Channels)-1].Medium != a.Medium) {
		// O primeiro fica sempre: diz por onde comecou.
		if len(s.Channels) == maxChannels {
			s.Channels = slices.Delete(s.Channels, 1, 2)
		}
		s.Channels, changed = append(s.Channels, Channel{a.Medium, now}), true
	}
	s.LastSeen, s.idle, s.Approximate = now, false, false
	return changed
}

// resume junta o que ja estava gravado desta mesma sessao antes de o servidor parar.
func (s *Session) resume(before Session) {
	for _, use := range before.Uses {
		if !slices.Contains(s.Uses, use) {
			s.Uses = append(s.Uses, use)
		}
	}
	if last := len(before.Channels) - 1; last >= 0 && len(s.Channels) > 0 && before.Channels[last].Medium == s.Channels[0].Medium {
		s.Channels = s.Channels[1:]
	}
	s.ID, s.StartedAt, s.Channels = before.ID, before.StartedAt, append(before.Channels, s.Channels...)
}

// pause: o agente diz que ja nao esta em uso. So se sabe a hora se ele tiver
// falado ha pouco.
func (s *Session) pause(now time.Time) {
	if s.idle {
		return
	}
	s.idle, s.Approximate = true, now.Sub(s.LastSeen) > silence
	if !s.Approximate {
		s.LastSeen = now
	}
}

// finish fecha a sessao na ultima hora conhecida.
func (s *Session) finish() {
	at := s.LastSeen
	if at.Before(s.StartedAt) {
		at = s.StartedAt // o relogio do computador andou para tras
	}
	s.EndedAt, s.Approximate = &at, s.Approximate || !s.idle
}

func (s *Session) state(now time.Time) string {
	switch {
	case s.EndedAt != nil:
		return StateEnded
	case s.idle || now.Sub(s.LastSeen) > 2*silence:
		return StatePaused
	}
	return StateLive
}

func (s *Session) copied() Session {
	out := *s
	out.Uses, out.Channels = slices.Clone(s.Uses), slices.Clone(s.Channels)
	return out
}
