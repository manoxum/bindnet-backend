package byid

import (
	"cmp"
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
		trace("chegou ligação de %s", masked(conn.Remote()))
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
		peer, why := answer(ctx, conn, me, false)
		if why == "" && f.On() {
			trace("apresentação aceite de %s", masked(conn.Remote()))
			f.Met(Met{Conn: conn, Peer: peer, Dialed: dialed})
		} else {
			trace("apresentação recusada de %s: %s", masked(conn.Remote()), cmp.Or(why, "entretanto desligado"))
			conn.Close()
		}
		return
	}
	f.reach(s, punched)
	if why := f.ask(ctx, conn, me, s, dialed); why != "" {
		trace("apresentação recusada de %s: %s", masked(conn.Remote()), why)
		if why != errSpare {
			f.reach(s, refused)
		}
		conn.Close()
	}
}

// errSpare: nao e falha, ja nao era preciso.
const errSpare = "já não era precisa"

// answer atende quem procura este no: o fingerprint sem nome a quem disser o ID certo, e a
// identidade so a quem, depois de o conferir, disser a sua.
func answer(ctx context.Context, conn *punch.Conn, me reverse.Hello, seeking bool) (reverse.Hello, string) {
	stream, err := conn.Accept(ctx)
	if err != nil {
		return reverse.Hello{}, "o outro não pediu nada"
	}
	defer stream.Close()
	l := wrap(stream)
	first, ok := l.hear()
	if !ok || first.Want != bindnetid.Of(me.Fingerprint) {
		return reverse.Hello{}, "não pediu o ID deste computador"
	}
	bare := me
	bare.NodeName = ""
	if l.out.Encode(said{Hello: bare, Seeking: seeking}) != nil {
		return reverse.Hello{}, "a ligação caiu"
	}
	theirs, ok := l.hear()
	if !ok || theirs.Hello.Fingerprint == "" || theirs.Hello.Fingerprint == me.Fingerprint || l.out.Encode(said{Hello: me}) != nil {
		return reverse.Hello{}, "o outro não se identificou"
	}
	_, _ = stream.Read(make([]byte, 1)) // espera que o outro feche: assim a resposta chega
	return theirs.Hello, ""
}

// ask e o lado de quem procura; devolve porque a ligacao nao serve, ou "". Se os dois se procuram, cada
// um responde tambem ao fio do outro.
func (f *Finder) ask(ctx context.Context, conn *punch.Conn, me reverse.Hello, s *search, dialed bool) string {
	serving, stop := context.WithCancel(ctx)
	defer stop()
	answered := make(chan struct{})
	go func() {
		defer close(answered)
		answer(serving, conn, me, true)
	}()
	stream, err := conn.Open(ctx)
	if err != nil {
		return "a ligação caiu"
	}
	defer stream.Close()
	l := wrap(stream)
	if l.out.Encode(said{Want: s.id}) != nil {
		return "a ligação caiu"
	}
	bare, ok := l.hear()
	if !ok || bindnetid.Of(bare.Hello.Fingerprint) != s.id || bare.Hello.Fingerprint == me.Fingerprint {
		return "quem respondeu não tem o ID pedido"
	}
	o := &offer{conn: conn, fingerprint: bare.Hello.Fingerprint, take: make(chan bool, 1), told: make(chan *Met, 1)}
	select {
	case s.found <- o:
	case <-s.ctx.Done():
		return errSpare
	}
	select {
	case take := <-o.take:
		if !take {
			return errSpare
		}
	case <-s.ctx.Done():
		return errSpare
	}
	_ = stream.SetDeadline(time.Now().Add(stepWait))
	full := said{}
	if l.out.Encode(said{Hello: me}) == nil {
		full, ok = l.hear()
	}
	if !ok || full.Hello.Fingerprint != o.fingerprint {
		o.told <- nil
		return "o outro não se identificou"
	}
	stream.Close()
	// o fio que responde tem de acabar antes: depois os fios sao de quem usa a ligacao
	if !bare.Seeking {
		stop()
	}
	<-answered
	o.told <- &Met{Conn: conn, Peer: full.Hello, Dialed: dialed, Searching: true, Both: bare.Seeking}
	return ""
}
