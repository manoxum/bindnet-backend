package behind

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/reverse"
	"bindnet/backend/internal/pairing/store"
	"bindnet/backend/internal/pairing/ways"
)

var (
	errNoWay = errors.New("nenhum caminho até ao outro Bindnet responde")
	errEarly = errors.New("à espera de ver se o outro Bindnet liga para cá")
)

// keep mantem ligacoes em espera nos nos que nao conseguem ligar para ca.
func (s *Behind) keep(ctx context.Context) {
	for {
		if all, err := store.List(ctx, s.DB); err == nil {
			s.prune(all)
			for _, p := range all {
				if p.Live(time.Now()) {
					s.fill(ctx, p)
				} else {
					s.wait(ctx, p)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(lookEvery):
		}
	}
}

// hidden: o outro no nao tem como ligar para ca. Ou viu este com o endereco de um NAT, ou
// so se encontram pela internet e este nao tem entrada por la (ate ele mostrar que liga).
func (s *Behind) hidden(ctx context.Context, p model.Pairing) bool {
	if s.Reach.Behind(p.ID) {
		return true
	}
	if p.PeerGateway == "" || s.Reach.HeardLately(p.ID) {
		return false
	}
	me, err := s.Identity(ctx)
	return err == nil && me.Gateway == ""
}

func (s *Behind) fill(ctx context.Context, p model.Pairing) {
	for !p.Mobile && s.hidden(ctx, p) && s.keeper.reserve(p.ID, waiting, time.Now()) {
		go s.hold(ctx, p)
	}
}

// hold abre uma ligacao, espera que o outro no a use e leva-a ao nginx deste.
func (s *Behind) hold(ctx context.Context, p model.Pairing) {
	stream, medium, err := s.open(ctx, p)
	if err != nil {
		s.keeper.release(p.ID)
		s.keeper.failed(p.ID, time.Now())
		if status := protocol.PeerStatus(err); status != 0 && status != http.StatusUnauthorized && status != http.StatusNotFound {
			log.Printf("[backend] ligacao em espera em %s: %v", p.PeerName, err)
		}
		return
	}
	s.keeper.worked(p.ID)
	stop := context.AfterFunc(ctx, func() { stream.Close() })
	defer stop()
	opened := time.Now()
	err = reverse.Wait(stream, func() bool {
		now, err := s.LiveByID(ctx, p.ID)
		// A do gateway renova-se: entretanto a internet direta pode ja servir.
		return err == nil && s.hidden(ctx, now) && (medium != media.Gateway || time.Since(opened) < renew)
	})
	s.keeper.release(p.ID)
	if err != nil {
		stream.Close()
		return
	}
	s.fill(ctx, p) // a seguinte abre-se ja, sem esperar pelo ciclo
	s.Carry(ctx, p, stream, medium)
}

// open liga ao outro no pelo melhor caminho (rede local, internet direta, gateway) e por
// dentro do TLS dele: quem estivesse no endereco dele sem ser ele, ou o servidor do
// gateway, nunca recebia um caminho ate este computador.
func (s *Behind) open(ctx context.Context, p model.Pairing) (io.ReadWriteCloser, string, error) {
	last := errNoWay
	for path := range s.Ways.Paths(ctx, p, nil) {
		if path.Opened {
			continue // e o outro que nos abriu esse
		}
		if path.Medium == media.Network && !s.Reach.Behind(p.ID) && !node.Settled() {
			return nil, "", errEarly // na mesma rede ele costuma chegar ca sozinho
		}
		stream, remote, err := s.through(ctx, p, path)
		if err == nil {
			return stream, mediumOf(path.Medium, remote), nil
		}
		last = err
	}
	return nil, "", last
}

func (s *Behind) through(ctx context.Context, p model.Pairing, path ways.Path) (io.ReadWriteCloser, string, error) {
	dialing, cancel := context.WithTimeout(ctx, openWait)
	defer cancel()
	conn, err := path.Dial(dialing)
	if err != nil {
		path.Missed()
		return nil, "", err
	}
	remote := ""
	if address := conn.RemoteAddr(); address != nil {
		remote, _, _ = net.SplitHostPort(address.String())
	}
	stream, err := protocol.UpgradeOver(ctx, conn, p, reversePath, reverseName, openWait)
	return stream, remote, err
}

// mediumOf: um endereco publico (um router com portas abertas) nao e rede local, e conta
// como o meio mais aberto.
func mediumOf(medium, remote string) string {
	switch {
	case medium == media.P2P || medium == media.Gateway:
		return medium
	case media.Local(remote):
		return media.Network // um cabo tambem e rede local
	}
	return media.Gateway
}
