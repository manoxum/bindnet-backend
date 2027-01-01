package byid

import (
	"context"
	"math/rand/v2"
	"net/netip"
	"slices"
	"time"

	"bindnet/backend/internal/pairing/dht"
)

// Qualquer um escreve na DHT: um endereco falso faz-nos bater a porta de terceiros. A
// batida e pequena e nao se amplifica; estes tetos limitam quantas saem.
const (
	span       = time.Minute // quanto se insiste num endereco
	knockEach  = time.Second
	again      = 2 * time.Minute  // uma ligacao de um candidato ainda se reconhece
	retry      = 20 * time.Second // quem nos procura volta a ser batido; quem se procura, logo
	maxActive  = 8
	maxPerIP   = 2
	maxPerWhen = 20 // novos por minuto
	remembered = 256
)

type candidate struct {
	search *search // nil: quem procura o ID deste no
	cancel context.CancelFunc
	busy   bool
	taken  bool // ja ha uma ligacao a apresentar-se
	last   time.Time
}

type table struct {
	all  map[netip.AddrPort]*candidate
	from time.Time
	used int
}

// add marca at como candidato, se os limites deixarem.
func (t *table) add(at netip.AddrPort, c *candidate, now time.Time) bool {
	if t.all == nil {
		t.all = map[netip.AddrPort]*candidate{}
	}
	if len(t.all) >= remembered {
		for one, old := range t.all {
			if !old.busy && now.Sub(old.last) >= again {
				delete(t.all, one)
			}
		}
	}
	old := t.all[at]
	// A procurar quem tambem nos procura: o furo que ja anda passa a ser o da procura.
	if old != nil && old.busy && !old.taken && old.search == nil {
		old.search = c.search
		return false
	}
	if old != nil && (old.busy || c.search == nil && old.search == nil && now.Sub(old.last) < retry) || old == nil && len(t.all) >= remembered {
		return false
	}
	active, same := 0, 0
	for one, other := range t.all {
		if other.busy {
			if active++; one.Addr() == at.Addr() {
				same++
			}
		}
	}
	if now.Sub(t.from) >= time.Minute {
		t.from, t.used = now, 0
	}
	if active >= maxActive || same >= maxPerIP || t.used >= maxPerWhen {
		return false
	}
	t.used++
	c.busy, c.last = true, now
	t.all[at] = c
	return true
}

// tried e quando se tentou at pela ultima vez; zero se nunca.
func (t *table) tried(at netip.AddrPort) time.Time {
	if c := t.all[at]; c != nil {
		return c.last
	}
	return time.Time{}
}

// drop desiste dos candidatos de s.
func (t *table) drop(s *search) {
	for at, c := range t.all {
		if c.search == s {
			if c.cancel != nil {
				c.cancel()
			}
			delete(t.all, at)
		}
	}
}

// chase bate a porta de cada candidato novo, ao acaso para o lixo nao tapar sempre os mesmos.
func (f *Finder) chase(ctx context.Context, socket Seeker, own netip.AddrPort, peers []netip.AddrPort, s *search) {
	peers = slices.Clone(peers)
	rand.Shuffle(len(peers), func(i, j int) { peers[i], peers[j] = peers[j], peers[i] })
	f.mu.Lock() // primeiro os que se tentaram ha mais tempo, para todos terem a vez
	slices.SortStableFunc(peers, func(a, b netip.AddrPort) int { return f.table.tried(a).Compare(f.table.tried(b)) })
	f.mu.Unlock()
	for _, at := range peers {
		if at == own || !dht.Usable(at) {
			continue
		}
		seeking, cancel := context.WithTimeout(ctx, f.Span)
		c := &candidate{search: s, cancel: cancel}
		f.mu.Lock()
		added := f.table.add(at, c, time.Now())
		if f.mu.Unlock(); !added {
			cancel()
			continue
		}
		trace("bato a %s", masked(at))
		f.reach(s, trying)
		go func() {
			defer cancel()
			conn, err := s.seek(socket)(seeking, at, func() time.Duration { return knockEach })
			if err == nil {
				trace("furo feito com %s", masked(at))
				f.arrived(conn, c, true)
				return
			}
			f.mu.Lock()
			taken, owner := c.taken, c.search
			if !taken {
				c.busy, c.last = false, time.Now()
			}
			f.mu.Unlock()
			if !taken && ctx.Err() == nil {
				to, why := failed(err)
				if to == silent && at.Addr() == own.Addr() { // poucos routers devolvem para dentro
					to = sameHouse
				}
				trace("furo expirou com %s: %s", masked(at), why)
				f.reach(owner, to)
			}
		}()
	}
}
