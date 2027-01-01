package byid

import (
	"context"
	"fmt"
	"slices"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/dht"
	"bindnet/backend/internal/pairing/path"
)

// search e uma procura em curso.
type search struct {
	id  string
	ctx context.Context
	// looking acaba quando a procura responde; os furos que ja andam seguem com ctx.
	looking context.Context
	found   chan *offer
	step    step         // com Finder.mu
	report  func(string) // o passo, para quem pediu; nil se ninguem esta a espera
	direct  bool         // so serve uma ligacao sem ninguem pelo meio
}

// Find procura o Bindnet de id ate ctx acabar. Devolve a ligacao ja apresentada. Antes de
// o outro dar o ID nada se envia alem do proprio ID; com dois fingerprints, nenhum.
func (f *Finder) Find(ctx context.Context, id string, report func(string)) (Met, error) {
	return f.find(ctx, &search{id: id, report: report})
}

// FindDirect faz o mesmo sem aceitar uma ligacao que passe por outros nos.
func (f *Finder) FindDirect(ctx context.Context, id string) (Met, error) {
	return f.find(ctx, &search{id: id, direct: true})
}

func (f *Finder) find(ctx context.Context, s *search) (Met, error) {
	end, free := s.begin(ctx)
	lingers := false
	f.mu.Lock()
	f.defaults()
	f.searches[s] = true
	f.mu.Unlock()
	defer func() {
		free()
		f.finish(s)
		if !lingers {
			f.leave(s, end)
		}
	}()
	failed := make(chan error, 1)
	s.say(starting)
	go f.hunt(s, failed)
	if f.Via != nil {
		go f.across(s)
	}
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
			at := best(offers)
			first := offers[at]
			offers, settled = slices.Delete(offers, at, at+1), nil
			first.take <- true
			select {
			case met := <-first.told:
				if met != nil {
					if lingers = met.Conn.Relayed(); lingers {
						go f.linger(s, first.fingerprint, end)
					}
					return *met, nil
				}
			case <-ctx.Done():
				go first.late()
				return Met{}, ctx.Err()
			}
			refuse()
		}
	}
}

// hunt anuncia-se nas batidas do ID e bate a quem la publicou a presenca.
func (f *Finder) hunt(s *search, failed chan<- error) {
	path.From(s.ctx).Begin(path.Public)
	presence, knocks := keys(s.id)
	var log changes
	var seen dht.Sightings
	for {
		socket, own, err := f.Punch(s.ctx)
		if err == nil {
			var said dht.Result
			said, err = f.lookup(s.looking, knocks, own.Port())
			// repete-se so quando muda a porta ou se deixa de haver quem aceite
			log.on(fmt.Sprint(own.Port(), said.Accepted > 0), "anunciei a procura: porta %d vista pelo STUN, %d aceitaram de %d nós", own.Port(), said.Accepted, said.Answered)
			if said.Seen.IsValid() && said.Seen != own.Addr() {
				log.trace("ip", "a DHT vê outro IP que o STUN: o anúncio pode apontar para o IP errado")
			}
		}
		if err == nil {
			result, lost := f.lookup(s.looking, presence, 0)
			if err = lost; err == nil {
				sure := seen.Sure(result, time.Now())
				log.trace("presenca", "li %d endereços para o ID procurado, %d confirmados", len(result.Peers), len(sure))
				if len(sure) == 0 {
					f.reach(s, unannounced)
				} else {
					path.From(s.ctx).End(path.Public, path.Found)
				}
				f.chase(s.ctx, socket, own, sure, s)
			}
		}
		if err != nil && s.looking.Err() == nil {
			path.From(s.ctx).End(path.Public, path.Unreachable)
			log.trace("falha", "procura na rede pública falhou: %v", err)
			if f.Via == nil {
				failed <- err
				return
			}
		}
		select {
		case <-s.looking.Done():
			return
		case <-time.After(f.SearchEach):
		}
	}
}
