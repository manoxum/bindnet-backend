package ways

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/reach"
	"bindnet/backend/internal/pairing/sealed"
)

// ErrOld: pelo gateway, um no antigo so aceita que o servidor abra o TLS e leia
// tudo. Nao se desce a isso sem se dizer: o pedido nao segue.
var ErrOld = errors.New("o outro Bindnet é antigo e, pelo gateway, o servidor leria o conteúdo; atualize-o, ou use a rede local")

const (
	sealedPort = "443"
	// openWait: quanto o outro no tem para aceitar o fio de bytes pelo gateway.
	openWait = 6 * time.Second
)

func (w *Ways) lan(p model.Pairing, channel string) (*sealed.Line, error) {
	target := w.address(channel)
	return w.Lines.To(p, target, func(ctx context.Context) (net.Conn, error) {
		ctx, cancel := context.WithTimeout(ctx, reach.Wait)
		defer cancel()
		return reach.Dial(ctx, "tcp", target)
	})
}

func (w *Ways) address(channel string) string {
	host, _, err := net.SplitHostPort(channel)
	if err != nil {
		return ""
	}
	port := w.SealedPort
	if port == "" {
		port = sealedPort
	}
	return net.JoinHostPort(host, port)
}

func (w *Ways) gateway(p model.Pairing, channel string) (*sealed.Line, error) {
	return w.Lines.To(p, channel, func(ctx context.Context) (net.Conn, error) {
		// A ligacao serve a outros pedidos: nao acaba com o que a abriu, nem conta
		// como ligacao dele (protocol.Sent): por aqui ainda nada dele saiu.
		stream, err := protocol.UpgradeAt(context.Background(), netaddr.Base(channel, ""), p, sealed.Suffix, sealed.Upgrade, openWait)
		switch {
		case protocol.PeerStatus(err) == http.StatusNotFound && !w.Lines.Known(p):
			return nil, ErrOld
		case err != nil:
			return nil, err
		}
		w.Lines.Proved(p.ID)
		return sealed.Stream(stream), nil
	})
}

func (w *Ways) internet(p model.Pairing) (*sealed.Line, error) {
	return w.Lines.To(p, media.P2P, func(ctx context.Context) (net.Conn, error) {
		if w.Internet == nil {
			return nil, sealed.ErrUnopened
		}
		return w.Internet(ctx, p)
	})
}
