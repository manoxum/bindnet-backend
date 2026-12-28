package reverse

import (
	"context"
	"io"
	"slices"
	"time"
)

// lane e o que espera de um no por um meio: cada pedido usa os meios que o dono aceita,
// e o gateway nunca passa por rede local.
type lane struct{ id, medium string }

// Park guarda uma ligacao que o no do emparelhamento id abriu por medium e ja provou ser
// dele. false: ja ha ligacoes que cheguem.
func (h *Hub) Park(id, medium string, stream io.ReadWriteCloser) (*Parked, bool) {
	at := lane{id, medium}
	p := &Parked{ReadWriteCloser: stream, ready: make(chan struct{})}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.parked[at]) >= maxParked {
		return nil, false
	}
	if h.parked == nil {
		h.parked, h.seen = map[lane][]*Parked{}, map[lane]time.Time{}
	}
	p.gone = func() { h.take(at, p) }
	p.watch = time.AfterFunc(silence, func() { h.expire(at, p) })
	h.parked[at], h.seen[at] = append(h.parked[at], p), time.Now()
	if h.came != nil {
		close(h.came)
		h.came = nil
	}
	go p.listen()
	return p, true
}

// take tira p da espera; false se ja la nao estava.
func (h *Hub) take(from lane, p *Parked) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	at := slices.Index(h.parked[from], p)
	if at >= 0 {
		h.parked[from] = slices.Delete(h.parked[from], at, at+1)
	}
	if len(h.parked[from]) == 0 {
		delete(h.parked, from)
	}
	return at >= 0
}

// Has diz se se chega agora a este no, por medium, pelo que ele abriu.
func (h *Hub) Has(id, medium string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.within(lane{id, medium}, recent)
}

func (h *Hub) within(at lane, age time.Duration) bool {
	return len(h.parked[at]) > 0 || time.Since(h.seen[at]) < age
}

// Within diz se houve ligacoes em espera ha menos de age, por qualquer meio.
func (h *Hub) Within(id string, age time.Duration) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for at := range h.seen {
		if at.id == id && h.within(at, age) {
			return true
		}
	}
	return false
}

// Keep fecha as que esperam de quem ja nao tem emparelhamento.
func (h *Hub) Keep(live func(id string) bool) {
	h.end(func(at lane) bool { return !live(at.id) })
}

func (h *Hub) end(which func(lane) bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for at := range h.seen {
		if which(at) {
			for _, p := range h.parked[at] {
				go p.Close()
			}
			delete(h.parked, at)
			delete(h.seen, at)
		}
	}
}

// Dial usa uma das ligacoes em espera; sem nenhuma, da um instante a seguinte.
func (h *Hub) Dial(ctx context.Context, id, medium string) (io.ReadWriteCloser, error) {
	at := lane{id, medium}
	limit := time.NewTimer(refill)
	defer limit.Stop()
	for {
		h.mu.Lock()
		var p *Parked
		if waiting := h.parked[at]; len(waiting) > 0 {
			p = waiting[len(waiting)-1]
			h.parked[at], h.seen[at] = waiting[:len(waiting)-1], time.Now()
		}
		if h.came == nil {
			h.came = make(chan struct{})
		}
		came := h.came
		h.mu.Unlock()
		if p == nil {
			if !h.Has(id, medium) {
				return nil, ErrNone
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-limit.C:
				return nil, ErrNone
			case <-came:
			}
			continue
		}
		p.taken.Store(true)
		p.watch.Reset(answer)
		if _, err := p.ReadWriteCloser.Write([]byte{Go}); err != nil {
			p.Close()
			continue
		}
		return p, nil
	}
}

// expire fecha uma ligacao calada. Se ja ia ser usada, o outro no desapareceu sem
// fechar nada, e as que restam sao da mesma rede.
func (h *Hub) expire(at lane, p *Parked) {
	select {
	case <-p.ready:
		return // atendeu mesmo agora
	default:
	}
	if p.taken.Load() {
		h.end(func(other lane) bool { return other == at })
	}
	p.Close()
}
