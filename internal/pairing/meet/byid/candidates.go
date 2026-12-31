package byid

import (
	"context"
	"math/rand/v2"
	"net/netip"
	"slices"
	"time"

	"bindnet/backend/internal/pairing/dht"
	"bindnet/backend/internal/pairing/punch"
)

// Qualquer um escreve na DHT: um endereco falso faz-nos bater a porta de terceiros. A
// batida e pequena e nao se amplifica; estes tetos limitam quantas saem.
const (
	span       = time.Minute // quanto se insiste num endereco
	knockEach  = time.Second
	again      = 2 * time.Minute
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
	if old != nil && (old.busy || now.Sub(old.last) < again && old.search == c.search) || old == nil && len(t.all) >= remembered {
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
	for _, at := range peers {
		if at == own || !dht.Usable(at) {
			continue
		}
		seeking, cancel := context.WithTimeout(ctx, f.Span)
		c := &candidate{search: s, cancel: cancel}
		f.mu.Lock()
		added := f.table.add(at, c, time.Now())
		f.mu.Unlock()
		if !added {
			cancel()
			continue
		}
		go func() {
			defer cancel()
			conn, err := socket.Seek(seeking, at, func() time.Duration { return knockEach })
			if err == nil {
				f.arrived(conn, c, true)
				return
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if !c.taken {
				c.busy, c.last = false, time.Now()
			}
		}()
	}
}

// arrived apresenta a primeira ligacao de um candidato; uma segunda fecha-se.
func (f *Finder) arrived(conn *punch.Conn, c *candidate, dialed bool) {
	f.mu.Lock()
	first := c.busy && !c.taken
	c.taken = c.taken || first
	s := c.search // ja nao muda
	f.mu.Unlock()
	if !first {
		conn.Close()
		return
	}
	c.cancel() // o furo ja nao e preciso
	defer func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		c.busy, c.last = false, time.Now()
	}()
	f.present(conn, s, dialed)
}
