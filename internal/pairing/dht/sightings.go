package dht

import (
	"net/netip"
	"time"
)

// forget: um endereco que deixou de aparecer volta a ter de se confirmar.
const forget = 3 * time.Minute

// Sightings lembra o que ja se leu sob uma chave. Ha nos da DHT que inventam: a cada leitura
// dao outro IP ao acaso, mesmo numa chave que ninguem usou. Bater a esses gastava os lugares
// do verdadeiro, incomodava terceiros e fazia dizer que o outro estava anunciado.
type Sightings struct{ last map[netip.AddrPort]time.Time }

// Sure devolve os enderecos ditos por dois nos, ou lidos duas vezes.
func (s *Sightings) Sure(r Result, now time.Time) []netip.AddrPort {
	if s.last == nil {
		s.last = map[netip.AddrPort]time.Time{}
	}
	for at, last := range s.last {
		if now.Sub(last) > forget {
			delete(s.last, at)
		}
	}
	all := []netip.AddrPort{}
	for _, at := range r.Peers {
		if _, again := s.last[at]; again || r.Votes[at] > 1 {
			all = append(all, at)
		}
		s.last[at] = now
	}
	return all
}
