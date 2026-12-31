package byid

import (
	"context"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/punch"
)

// search e uma procura em curso.
type search struct {
	id    string
	ctx   context.Context
	found chan *offer
}

// offer e um candidato que ja deu o ID pedido, a espera de se saber se e o unico.
type offer struct {
	conn        *punch.Conn
	fingerprint string
	take        chan bool // true: apresenta-te; false: larga
	told        chan *Met
}

// Find procura o Bindnet de id ate ctx acabar. Devolve a ligacao ja apresentada. Antes de
// o outro dar o ID nada se envia alem do proprio ID; com dois fingerprints, nenhum.
func (f *Finder) Find(ctx context.Context, id string) (Met, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s := &search{id: id, ctx: ctx, found: make(chan *offer)}
	f.mu.Lock()
	f.defaults()
	f.searches[s] = true
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.searches, s)
		f.table.drop(s)
		if f.client != nil && f.stop == nil && len(f.searches) == 0 {
			f.client.Close()
			f.client = nil
		}
	}()
	failed := make(chan error, 1)
	go f.hunt(s, failed)
	offers := []*offer{}
	refuse := func() {
		for _, o := range offers {
			o.take <- false
		}
		offers = nil
	}
	defer func() { refuse() }()
	var settled <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return Met{}, ctx.Err()
		case err := <-failed:
			return Met{}, err
		case o := <-s.found:
			if offers = append(offers, o); settled == nil {
				settled = time.After(f.Settle)
			}
		case <-settled:
			for _, o := range offers[1:] {
				if o.fingerprint != offers[0].fingerprint {
					return Met{}, bindnetid.ErrAmbiguous
				}
			}
			first := offers[0]
			offers, settled = offers[1:], nil
			first.take <- true
			select {
			case met := <-first.told:
				if met != nil {
					return *met, nil
				}
			case <-ctx.Done():
				return Met{}, ctx.Err()
			}
			refuse()
		}
	}
}

// hunt anuncia-se nas batidas do ID e bate a quem la publicou a presenca.
func (f *Finder) hunt(s *search, failed chan<- error) {
	presence, knocks := keys(s.id)
	for {
		socket, own, err := f.Punch(s.ctx)
		if err == nil {
			_, err = f.lookup(s.ctx, knocks, own.Port())
		}
		if err == nil {
			peers, lost := f.lookup(s.ctx, presence, 0)
			if err = lost; err == nil {
				f.chase(s.ctx, socket, own, peers, s)
			}
		}
		if err != nil && s.ctx.Err() == nil {
			failed <- err
			return
		}
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(f.SearchEach):
		}
	}
}
