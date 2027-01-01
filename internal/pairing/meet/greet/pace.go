package greet

import "time"

// Pace limita as chegadas de quem nao se espera.
type Pace struct {
	from time.Time
	used int
}

// Allow deixa passar most por minuto.
func (p *Pace) Allow(now time.Time, most int) bool {
	if now.Sub(p.from) >= time.Minute {
		p.from, p.used = now, 0
	}
	p.used++
	return p.used <= most
}
