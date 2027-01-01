// Package laps limita as voltas da varredura de portas (ver punch/sweep.go).
package laps

import (
	"net/netip"
	"time"
)

// Who e por quem se bate a uma porta.
type Who byte

const (
	Person   Who = iota // alguem o pediu agora, e passa a frente
	Known               // um par que se perdeu de vista; pode estar desligado por muito tempo
	Stranger            // quem procura este no: o endereco pode ser de terceiros
)

// Most sao as voltas por hora ao mesmo IP, e MaxStrange as de estranhos ao todo.
var Most = map[Who]int{Person: 20, Known: 12, Stranger: 6}

const (
	MaxStrange = 12
	PerHour    = time.Hour
	knownEach  = 5 * time.Minute // espalhadas: um par que volta nao espera pela hora seguinte
)

// Count conta as voltas da ultima hora. Quem o usa tranca-o.
type Count struct {
	from    time.Time
	strange int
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
		*l = Count{from: now, by: map[lane]int{}, last: map[netip.Addr]time.Time{}}
	}
	at := lane{to, why}
	if l.by[at] >= Most[why] || why == Stranger && l.strange >= MaxStrange || why == Known && now.Sub(l.last[to]) < knownEach {
		return false
	}
	switch why {
	case Stranger:
		l.strange++
	case Known:
		l.last[to] = now
	}
	l.by[at]++
	return true
}
