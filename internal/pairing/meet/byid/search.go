package byid

import (
	"context"
	"fmt"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/dht"
	"bindnet/backend/internal/pairing/punch"
)

// search e uma procura em curso.
type search struct {
	id     string
	ctx    context.Context
	found  chan *offer
	step   step         // com Finder.mu
	report func(string) // o passo, para quem pediu; nil se ninguem esta a espera
	direct bool         // so serve uma ligacao sem ninguem pelo meio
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
func (f *Finder) Find(ctx context.Context, id string, report func(string)) (Met, error) {
	return f.find(ctx, &search{id: id, report: report})
}

// FindDirect faz o mesmo sem aceitar uma ligacao que passe por outros nos.
func (f *Finder) FindDirect(ctx context.Context, id string) (Met, error) {
	return f.find(ctx, &search{id: id, direct: true})
}

func (f *Finder) find(ctx context.Context, s *search) (Met, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.ctx, s.found = ctx, make(chan *offer)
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
			first := offers[0]
			offers, settled = offers[1:], nil
			first.take <- true
			select {
			case met := <-first.told:
				if met != nil {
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
	presence, knocks := keys(s.id)
	var log changes
	var seen dht.Sightings
	for {
		socket, own, err := f.Punch(s.ctx)
		if err == nil {
			var said dht.Result
			said, err = f.lookup(s.ctx, knocks, own.Port())
			// repete-se so quando muda a porta ou se deixa de haver quem aceite
			log.on(fmt.Sprint(own.Port(), said.Accepted > 0), "anunciei a procura: porta %d vista pelo STUN, %d aceitaram de %d nós", own.Port(), said.Accepted, said.Answered)
			if said.Seen.IsValid() && said.Seen != own.Addr() {
				log.trace("ip", "a DHT vê outro IP que o STUN: o anúncio pode apontar para o IP errado")
			}
		}
		if err == nil {
			result, lost := f.lookup(s.ctx, presence, 0)
			if err = lost; err == nil {
				sure := seen.Sure(result, time.Now())
				log.trace("presenca", "li %d endereços para o ID procurado, %d confirmados", len(result.Peers), len(sure))
				if len(sure) == 0 {
					f.reach(s, unannounced)
				}
				f.chase(s.ctx, socket, own, sure, s)
			}
		}
		if err != nil && s.ctx.Err() == nil {
			log.trace("falha", "procura na rede pública falhou: %v", err)
			if f.Via == nil {
				failed <- err
				return
			}
		}
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(f.SearchEach):
		}
	}
}
