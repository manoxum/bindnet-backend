// Package laps limita as voltas da varredura de portas (ver punch/sweep.go).
package laps

import (
	"net/netip"
	"time"
)

// Who e por quem se bate a uma porta.
type Who byte

const (
	Person     Who = iota // alguem o pediu agora, e passa a frente
	Known                 // um par que se perdeu de vista; pode estar desligado por muito tempo
	Stranger              // quem procura este no: o endereco pode ser de terceiros
	Introduced            // o mesmo, mas apresentado por um no ja emparelhado
)

// Unasked: ninguem daqui pediu para la chegar.
func (w Who) Unasked() bool { return w == Stranger || w == Introduced }

// Most sao as voltas por hora ao mesmo IP, e MaxStrange as de estranhos ao todo (outras tantas
// para os apresentados pela malha).
var Most = map[Who]int{Person: 20, Known: 12, Stranger: 6, Introduced: 6}

const (
	MaxStrange = 12
	PerHour    = time.Hour
	knownEach  = 5 * time.Minute // espalhadas: um par que volta nao espera pela hora seguinte
)

// Count conta as voltas da ultima hora. Quem o usa tranca-o.
type Count struct {
	from    time.Time
	strange map[Who]int
	by      map[lane]int
	last    map[netip.Addr]time.Time // as de Known
}

type lane struct {
	to  netip.Addr
	why Who
}

// Allow diz se se pode dar mais uma.
func (l *Count) Allow(now time.Time, to netip.Addr, why Who) bool {
	if now.Sub(l.from) >= PerHour {
		*l = Count{from: now, strange: map[Who]int{}, by: map[lane]int{}, last: map[netip.Addr]time.Time{}}
	}
	at := lane{to, why}
	if l.by[at] >= Most[why] || why.Unasked() && l.strange[why] >= MaxStrange || why == Known && now.Sub(l.last[to]) < knownEach {
		return false
	}
	switch why {
	case Stranger, Introduced:
		l.strange[why]++
	case Known:
		l.last[to] = now
	}
	l.by[at]++
	return true
}
