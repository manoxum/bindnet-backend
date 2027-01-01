package byid

import (
	"context"
	"slices"
	"time"
)

// begin prende s a parent e da o que a acaba. A procura pode durar mais do que quem a pediu:
// com a ligacao pela malha ja entregue, a direta continua a tentar-se (ver linger).
func (s *search) begin(parent context.Context) (end, free func()) {
	ctx, cancel := context.WithCancel(context.WithoutCancel(parent))
	s.ctx, s.found = ctx, make(chan *offer)
	var stop context.CancelFunc
	s.looking, stop = context.WithCancel(ctx)
	follow := context.AfterFunc(parent, cancel)
	return cancel, func() { follow(); stop() }
}

// finish: s ja respondeu, e deixa de precisar da rede publica.
func (f *Finder) finish(s *search) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.searches, s)
	if f.client != nil && f.stop == nil && len(f.searches) == 0 {
		f.client.Close()
		f.client = nil
	}
}

// leave acaba s de vez, com os furos dela.
func (f *Finder) leave(s *search, end func()) {
	end()
	f.mu.Lock()
	defer f.mu.Unlock()
	f.table.drop(s)
}

// best e a resposta a aceitar: a primeira sem ninguem pelo meio ou, sem nenhuma, a primeira.
func best(offers []*offer) int {
	return max(slices.IndexFunc(offers, func(o *offer) bool { return !o.conn.Relayed() }), 0)
}

// linger fica a espera de uma ligacao direta ao no a quem ja se chegou pela malha, pelos furos que
// ja andam. Entrega-a como outra qualquer: so passa a ser a usada depois de provada, e o pedido
// que ja seguiu nao muda de caminho.
func (f *Finder) linger(s *search, fingerprint string, end func()) {
	defer f.leave(s, end)
	over := time.After(f.Span)
	for {
		var o *offer
		select {
		case <-over:
			return
		case <-s.ctx.Done():
			return
		case o = <-s.found:
		}
		if o.fingerprint != fingerprint || o.conn.Relayed() {
			o.take <- false
			continue
		}
		o.take <- true
		select {
		case met := <-o.told:
			if met != nil {
				trace("ligação direta feita depois de a malha já servir")
				f.Met(*met)
				return
			}
		case <-s.ctx.Done():
			go o.late()
			return
		}
	}
}
