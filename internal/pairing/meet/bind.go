package meet

import (
	"context"
	"io"
	"net"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/meet/linklog"
	"bindnet/backend/internal/pairing/meet/phones"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/reverse"
	"bindnet/backend/internal/pairing/sealed"
)

const (
	upgradeWait = 3 * time.Second
	proveEach   = 500 * time.Millisecond
	checkEach   = 3 * time.Second
	// maxMisses: tantas provas falhadas e quem la esta nao e o no emparelhado.
	maxMisses = 12
	// idle: uma ligacao que nao levou a emparelhamento nenhum fecha-se.
	idle = 2 * time.Minute
)

// tend segue uma ligacao ate acabar: emparelhados os dois, prova quem la esta e passa a
// usa-la; sem emparelhamento nem pedido por concluir, fecha-a.
func (s *Service) tend(l *link) {
	defer s.drop(l)
	if l.peer.Phone {
		s.tendPhone(l)
		return
	}
	misses := 0
	for {
		wait := checkEach
		p, paired, pending := s.between(context.Background(), l)
		switch {
		case paired && l.id == p.ID:
		case l.id != "":
			return // revogado, ou ja e outro emparelhamento
		case paired:
			if err := s.prove(l, p); err == nil {
				s.bind(l, p)
				break
			} else if misses++; misses == maxMisses/4 {
				s.tell(l, Failed, "já há um emparelhamento ativo com "+p.PeerName+", mas o outro lado não o reconhece ("+err.Error()+"); revogue-o aqui e volte a pedir")
			}
			if misses >= maxMisses {
				return
			}
			wait = proveEach * time.Duration(min(misses, 10))
		case !pending && time.Since(l.since) > idle:
			return
		default:
			wait = proveEach
		}
		select {
		case <-l.conn.Done():
			return
		case <-time.After(wait):
		}
	}
}

// prove faz o TLS dos dois nos por dentro da ligacao: so o no emparelhado tem o certificado.
func (s *Service) prove(l *link, p model.Pairing) error {
	ctx, cancel := context.WithTimeout(context.Background(), upgradeWait)
	defer cancel()
	var once sealed.Lines
	line, err := once.To(p, "prove", func(ctx context.Context) (net.Conn, error) {
		stream, err := l.direct(ctx, p)
		if err != nil {
			return nil, err
		}
		return sealed.Stream(stream), nil
	})
	if err != nil {
		return err
	}
	conn, err := line.Dial(ctx)
	if err != nil {
		return err
	}
	return conn.Close()
}

func (s *Service) bind(l *link, p model.Pairing) {
	wire := &reverse.Wire{Open: func(ctx context.Context) (io.ReadWriteCloser, error) { return l.direct(ctx, p) }, End: l.conn.Close}
	s.mu.Lock()
	l.wire, l.id = wire, p.ID
	for other := range s.links {
		if other != l && other.id == p.ID {
			go other.conn.Close() // o outro lado voltou a ligar: a antiga ja nao presta
		}
	}
	s.mu.Unlock()
	s.Ways.Reverse.Bind(p.ID, media.P2P, wire)
	s.keep(p.ID, l.conn.Remote())
	s.tell(l, Linked, "")
	linklog.Ready(about(l), p)
	s.Changed()
}

// tell diz a quem procurava este endereco como acabou.
func (s *Service) tell(l *link, state, message string) {
	if m := s.meetingAt(l.conn.Remote()); m != nil {
		s.change(m, func() {
			m.PeerName, m.PairingID = l.peer.NodeName, l.id
			m.end(state, message)
		})
	}
}

func (s *Service) drop(l *link) {
	l.conn.Close()
	s.Ways.Reverse.Part(l.over)
	closed(l)
	s.mu.Lock()
	delete(s.links, l)
	s.mu.Unlock()
	if l.wire != nil && s.Ways.Reverse.Unbind(l.id, media.P2P, l.wire) {
		s.Changed()
	}
}

// tendPhone segue a ligacao de um telefone enquanto o emparelhamento dele valer ou
// estiver a meio; a de quem nao chega a pedir nada fecha-se como as outras.
func (s *Service) tendPhone(l *link) {
	var last time.Time
	for {
		wanted, err := phones.Wanted(context.Background(), s.DB, l.peer.Fingerprint)
		switch {
		case wanted || err != nil:
			last = time.Now()
		case !last.IsZero() && time.Since(last) > lastWord, last.IsZero() && time.Since(l.since) > idle:
			return
		}
		select {
		case <-l.conn.Done():
			return
		case <-time.After(checkEach):
		}
	}
}
