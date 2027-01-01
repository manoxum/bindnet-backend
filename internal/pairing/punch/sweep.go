package punch

import (
	"context"
	"net/netip"
	"time"

	"bindnet/backend/internal/pairing/punch/laps"
)

// Um NAT simetrico da outra porta a cada destino: o endereco que o outro no anuncia nao e
// aquele por onde as batidas dele saem, e o NAT deste deita-as fora. Mas as operadoras dao a
// cada cliente um bloco de portas, usado quase por ordem. Se o NAT deste for estavel (a mesma
// porta para todos os destinos), bate-se a todas as portas perto da anunciada: cada uma fica
// aberta deste lado e a batida do outro entra, venha de qual vier (ver docs/SoT/find-by-id.md).
const (
	// sweepAfter: primeiro so a porta anunciada, que chega em quase todos os casos.
	sweepAfter = 4 * time.Second
	// Um NAT esquece ao fim de uns 30 s uma porta sem resposta: uma volta inteira (1024
	// portas) demora 16 s.
	sweepEach  = 250 * time.Millisecond
	sweepBurst = 16
	block      = 512
	ahead      = 64
	lowest     = 1024
	// sweepRests: depois das primeiras voltas insiste-se pouco, que o outro pode estar desligado.
	sweepLaps  = 3
	sweepRests = 2 * time.Minute
)

// around sao as portas a bater por ordem: as que se seguem a anunciada, o resto do bloco
// dela e o bloco seguinte.
func around(port uint16) []uint16 {
	ports, seen := make([]uint16, 0, 2*block), map[int]bool{int(port): true}
	add := func(from, to int) {
		for one := from; one < to; one++ {
			if one >= lowest && one <= 65535 && !seen[one] {
				seen[one] = true
				ports = append(ports, uint16(one))
			}
		}
	}
	start := int(port) / block * block
	add(int(port)+1, int(port)+1+ahead)
	add(start, start+2*block)
	return ports
}

// Steady: viu-se que o NAT deste computador usa a mesma porta para todos os destinos. So
// assim vale a pena varrer: num simetrico gastava as portas do proprio cliente para nada.
func (s *Socket) Steady() bool { return s.steady.Load() }

// sweep bate as portas em volta de to ate ctx acabar ou o outro se ouvir. Uma varredura de
// cada vez em todo o socket: enderecos falsos nao somam trafego. A estranhos, uma volta so.
func (s *Socket) sweep(ctx context.Context, t *target, to netip.AddrPort) {
	if !pause(ctx, sweepAfter) {
		return
	}
	ports := around(to.Port())
	for lap := 0; t.why != laps.Stranger || lap == 0; lap++ {
		if lap >= sweepLaps && !pause(ctx, sweepRests) {
			return
		}
		for !s.Steady() || t.why != laps.Person && s.eager.Load() > 0 {
			if !pause(ctx, sweepEach) {
				return
			}
		}
		s.mu.Lock()
		allowed := s.laps.Allow(time.Now(), to.Addr(), t.why)
		s.mu.Unlock()
		if allowed && !s.turn(ctx, t, to.Addr(), ports) || !pause(ctx, sweepEach) {
			return
		}
	}
}

// turn espera pela vez e da uma volta. So entao conta como pressa: nas pausas, e sem voltas
// para dar, a procura de um par desligado nao tira a vez a ninguem.
func (s *Socket) turn(ctx context.Context, t *target, to netip.Addr, ports []uint16) bool {
	if t.why == laps.Person {
		s.eager.Add(1)
		defer s.eager.Add(-1)
	}
	select {
	case s.sweeping <- struct{}{}:
	case <-ctx.Done():
		return false
	}
	defer func() { <-s.sweeping }()
	return s.lap(ctx, t, to, ports)
}

// lap da uma volta as portas; false quando ja nao e preciso.
func (s *Socket) lap(ctx context.Context, t *target, to netip.Addr, ports []uint16) bool {
	packet := knock{kind: ask, mine: t.id}.bytes()
	for i, port := range ports {
		if t.got.Load() {
			return false
		}
		if t.why != laps.Person && s.eager.Load() > 0 {
			return t.why == laps.Known // da a vez, e so o par tenta outra vez
		}
		s.send(packet, netip.AddrPortFrom(to, port))
		if (i+1)%sweepBurst == 0 && !pause(ctx, sweepEach) {
			return false
		}
	}
	return true
}

// pause espera; false se ctx acabou antes.
func pause(ctx context.Context, wait time.Duration) bool {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
