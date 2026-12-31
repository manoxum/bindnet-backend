package byid

import (
	"context"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/punch"
	"bindnet/backend/internal/pairing/reverse"
)

// Accept fica com a ligacao se ela vier de um candidato recente, que nunca segue pelo
// caminho de quem diz logo o nome; false deixa-a a quem chamou.
func (f *Finder) Accept(conn *punch.Conn) bool {
	f.mu.Lock()
	c := f.table.all[conn.Remote()]
	ok := c != nil && (c.busy || time.Since(c.last) < again)
	f.mu.Unlock()
	if ok {
		f.arrived(conn, c, false)
	}
	return ok
}

// present apresenta os dois lados. Bloqueia ate acabar; a ligacao que falhar fecha-se.
func (f *Finder) present(conn *punch.Conn, s *search, dialed bool) {
	ctx, cancel := context.WithTimeout(context.Background(), stepWait)
	defer cancel()
	me, err := f.Me(ctx)
	if err != nil {
		conn.Close()
		return
	}
	if s == nil {
		peer, ok := answer(ctx, conn, me, false)
		if ok && f.On() {
			f.Met(Met{Conn: conn, Peer: peer, Dialed: dialed})
		} else {
			conn.Close()
		}
		return
	}
	if !f.ask(ctx, conn, me, s, dialed) {
		conn.Close()
	}
}

// answer atende quem procura este no: o fingerprint sem nome a quem disser o ID certo, e a
// identidade so a quem, depois de o conferir, disser a sua.
func answer(ctx context.Context, conn *punch.Conn, me reverse.Hello, seeking bool) (reverse.Hello, bool) {
	stream, err := conn.Accept(ctx)
	if err != nil {
		return reverse.Hello{}, false
	}
	defer stream.Close()
	l := wrap(stream)
	first, ok := l.hear()
	if !ok || first.Want != bindnetid.Of(me.Fingerprint) {
		return reverse.Hello{}, false
	}
	bare := me
	bare.NodeName = ""
	if l.out.Encode(said{Hello: bare, Seeking: seeking}) != nil {
		return reverse.Hello{}, false
	}
	theirs, ok := l.hear()
	if !ok || theirs.Hello.Fingerprint == "" || theirs.Hello.Fingerprint == me.Fingerprint || l.out.Encode(said{Hello: me}) != nil {
		return reverse.Hello{}, false
	}
	_, _ = stream.Read(make([]byte, 1)) // espera que o outro feche: assim a resposta chega
	return theirs.Hello, true
}

// ask e o lado de quem procura; false se a ligacao nao serve. Se os dois se procuram, cada
// um responde tambem ao fio do outro.
func (f *Finder) ask(ctx context.Context, conn *punch.Conn, me reverse.Hello, s *search, dialed bool) bool {
	serving, stop := context.WithCancel(ctx)
	defer stop()
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		answer(serving, conn, me, true)
	}()
	stream, err := conn.Open(ctx)
	if err != nil {
		return false
	}
	defer stream.Close()
	l := wrap(stream)
	if l.out.Encode(said{Want: s.id}) != nil {
		return false
	}
	bare, ok := l.hear()
	if !ok || bindnetid.Of(bare.Hello.Fingerprint) != s.id || bare.Hello.Fingerprint == me.Fingerprint {
		return false
	}
	o := &offer{conn: conn, fingerprint: bare.Hello.Fingerprint, take: make(chan bool, 1), told: make(chan *Met, 1)}
	select {
	case s.found <- o:
	case <-s.ctx.Done():
		return false
	}
	select {
	case take := <-o.take:
		if !take {
			return false
		}
	case <-s.ctx.Done():
		return false
	}
	_ = stream.SetDeadline(time.Now().Add(stepWait))
	full := said{}
	if l.out.Encode(said{Hello: me}) == nil {
		full, ok = l.hear()
	}
	if !ok || full.Hello.Fingerprint != o.fingerprint {
		o.told <- nil
		return false
	}
	stream.Close()
	// o fio que responde tem de acabar antes: depois os fios sao de quem usa a ligacao
	if !bare.Seeking {
		stop()
	}
	<-answered
	o.told <- &Met{Conn: conn, Peer: full.Hello, Dialed: dialed, Searching: true, Both: bare.Seeking}
	return true
}
