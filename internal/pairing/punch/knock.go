package punch

import (
	"bytes"
	"crypto/rand"
	"net/netip"
	"sync/atomic"
	"time"

	"bindnet/backend/internal/pairing/punch/laps"
)

// Uma batida abre o NAT deste lado para o endereco do outro e pergunta se de la se ouve.
// Tem sempre o mesmo tamanho, e a resposta tambem: ninguem a usa para multiplicar trafego.
// O primeiro octeto distingue-a do QUIC e do STUN, que chegam ao mesmo socket.
const (
	magic     = "\x02bindnet1"
	nonceSize = 16
	knockSize = len(magic) + 1 + 2*nonceSize

	ask       byte = 0
	listening byte = 1 // resposta: quem bate que ligue
	seeking   byte = 2 // resposta: tambem anda a tua procura
	signed    byte = 3 // um telefone emparelhado: mine leva a hora, echo a assinatura (ver phone.go)
)

type nonce [nonceSize]byte

func newNonce() (n nonce) { _, _ = rand.Read(n[:]); return n }

type knock struct {
	kind       byte
	mine, echo nonce
}

func (k knock) bytes() []byte {
	return append(append(append([]byte(magic), k.kind), k.mine[:]...), k.echo[:]...)
}

func readKnock(packet []byte) (k knock, ok bool) {
	rest, ok := bytes.CutPrefix(packet, []byte(magic))
	if !ok || len(packet) != knockSize || rest[0] > signed {
		return k, false
	}
	k.kind = rest[0]
	copy(k.mine[:], rest[1:])
	copy(k.echo[:], rest[1+nonceSize:])
	return k, true
}

// target e um endereco que este no procura.
type target struct {
	id    nonce
	heard chan heard
	why   laps.Who
	// para o registo: chegou algo desse endereco, ou do mesmo IP por outra porta
	got, elsewhere atomic.Bool
}

// heard: as batidas passam nos dois sentidos com quem esta em at.
type heard struct {
	at   netip.AddrPort
	mine bool // e este que liga
}

// seeks da a procura a que pertence o que chega de from: a desse endereco ou, se o NAT do
// outro lado mudou de porta, a desse IP. echo escolhe entre varias; sem ele, a de numero
// mais baixo, sempre a mesma. Com s.mu.
func (s *Socket) seeks(from netip.AddrPort, echo *nonce) *target {
	if t := s.targets[from]; t != nil && (echo == nil || t.id == *echo) {
		return t
	}
	var found *target
	for at, t := range s.targets {
		if at.Addr() != from.Addr() || echo != nil && t.id != *echo {
			continue
		}
		if found == nil || bytes.Compare(t.id[:], found.id[:]) < 0 {
			found = t
		}
	}
	return found
}

func (s *Socket) knocked(from netip.AddrPort, k knock) {
	if k.kind == signed {
		s.signedKnock(from, k)
		return
	}
	s.mu.Lock()
	var echo *nonce
	if k.kind != ask {
		echo = &k.echo
	}
	t := s.seeks(from, echo)
	if t != nil {
		t.got.Store(true)
		t.elsewhere.Store(s.targets[from] != t)
	}
	s.mu.Unlock()
	if k.kind == ask {
		reply := knock{kind: seeking, echo: k.mine}
		switch {
		case t != nil:
			reply.mine = t.id
		case s.Known(from) || s.Listening() && s.replies.allow(time.Now()):
			reply.kind = listening
		default:
			return // calado: um porto fechado nao diz que ca esta
		}
		s.send(reply.bytes(), from)
		return
	}
	if t == nil {
		return
	}
	// Procurando-se os dois, liga so um: o de numero mais baixo.
	select {
	case t.heard <- heard{from, k.kind == listening || bytes.Compare(t.id[:], k.mine[:]) < 0}:
	default:
	}
}

// pace deixa passar burst por segundo.
type pace struct {
	burst int
	from  time.Time
	used  int
}

func (p *pace) allow(now time.Time) bool {
	if now.Sub(p.from) >= time.Second {
		p.from, p.used = now, 0
	}
	p.used++
	return p.used <= p.burst
}
