package byid

import (
	"context"
	"net/netip"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/dht"
	"bindnet/backend/internal/pairing/punch"
)

// watch publica a presenca deste no e bate a quem o procura.
func (f *Finder) watch(ctx context.Context) {
	var announced time.Time
	var said netip.AddrPort
	var log changes
	var seen dht.Sightings
	for {
		me, err := f.Me(ctx)
		socket, own, lost := f.Punch(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil || lost != nil:
			log.trace("porta", "à espera: sem identidade ou sem porta pública do STUN (%v %v)", err, lost)
		default:
			presence, knocks := keys(bindnetid.Of(me.Fingerprint))
			if own != said || time.Since(announced) > announceEach {
				result, err := f.lookup(ctx, presence, own.Port())
				trace("anunciei-me: porta %d vista pelo STUN, %d nós responderam, %d aceitaram (%v)", own.Port(), result.Answered, result.Accepted, err)
				if err == nil && result.Accepted > 0 {
					announced, said = time.Now(), own
				}
				if result.Seen.IsValid() && result.Seen != own.Addr() {
					trace("a DHT vê outro IP que o STUN: o anúncio pode apontar para o IP errado")
				}
			}
			result, err := f.lookup(ctx, knocks, 0)
			sure := seen.Sure(result, time.Now())
			log.trace("batidas", "li %d endereços a procurar-me, %d confirmados (%v)", len(result.Peers), len(sure), err)
			f.chase(ctx, socket, own, sure, nil)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(f.WatchEach):
		}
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
