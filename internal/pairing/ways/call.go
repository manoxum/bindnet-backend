package ways

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/reverse"
	"bindnet/backend/internal/pairing/sealed"
	"bindnet/backend/internal/pairing/signing"
)

// Call faz o mesmo que protocol.CallPeer, a qualquer altura do emparelhamento, e
// vai cifrado sempre que ja se sabe a quem: com a CA do outro no e a chave
// partilhada, nada segue em HTTP simples nem fica a vista do gateway. Antes disso
// (pedido, recusa) nao ha com que o cifrar. Sem
// chave nao assina.
func (w *Ways) Call(ctx context.Context, p model.Pairing, panelPort, method, suffix string, body, out any) error {
	channels := w.Channels(p)
	if len(channels) == 0 {
		return errors.New("nenhum canal conhecido para o outro Bindnet")
	}
	var failures []string
	var refusal error
	for _, channel := range channels {
		err := w.CallAt(ctx, p, channel, panelPort, method, suffix, body, out)
		if err == nil {
			return nil
		}
		var refused *protocol.PeerError
		if errors.As(err, &refused) && refused.Status < 500 {
			if refused.Final {
				return err
			}
			// Um IP guardado pode ja ser de outro servidor: a recusa so vale se
			// nenhum outro canal chegar ao Bindnet certo.
			if refusal == nil {
				refusal = err
			}
			continue
		}
		failures = append(failures, channel+": "+err.Error())
	}
	if refusal != nil {
		return refusal
	}
	return fmt.Errorf("o outro Bindnet não respondeu (%s)", strings.Join(failures, "; "))
}

// CallAt faz o mesmo por um so canal, que pode ainda nao estar guardado.
func (w *Ways) CallAt(ctx context.Context, p model.Pairing, channel, panelPort, method, suffix string, body, out any) error {
	var over http.RoundTripper = bare{p.ID, p.SharedKey, http.DefaultTransport}
	announced := reverse.IsChannel(channel)
	if announced && p.State != model.StateActive {
		link := w.Reverse.At(channel)
		if link == nil {
			return reverse.ErrNone
		}
		over = bare{p.ID, p.SharedKey, link}
	}
	plain := func() error {
		target := netaddr.Base(channel, panelPort)
		if target == "" {
			return fmt.Errorf("canal inválido: %s", channel)
		}
		return protocol.CallBase(ctx, over, target, method, suffix, body, p, out)
	}
	// Um anuncio so da para a API de emparelhamento, em claro, como o primeiro pedido:
	// ate as pessoas confirmarem o codigo nao se sabe quem la esta.
	if p.SharedKey == "" || p.PeerCA == "" || announced && p.State != model.StateActive {
		return plain()
	}
	gateway := strings.HasPrefix(channel, "https://")
	if gateway && p.State == model.StatePendingIn {
		return plain() // o outro no so conhece a chave depois de ler esta mensagem
	}
	open := w.lan
	switch {
	case gateway:
		open = w.gateway
	case announced:
		open = func(p model.Pairing, _ string) (*sealed.Line, error) { return w.reversed(p, w.reversedBy(p.ID)) }
	}
	line, err := open(p, channel)
	if err != nil {
		return err
	}
	err = protocol.CallBase(ctx, line, base, method, suffix, body, p, out)
	if gateway && (errors.Is(err, ErrOld) || ended(err)) {
		// Os avisos vao assinados e nao levam segredos; sem eles nem uma revogacao
		// chegava ao outro lado.
		return plain()
	}
	return err
}

// ended: o outro no provou que nao abre o fio porque o emparelhamento nao esta
// ativo la. Uma recusa sem prova pode ser do servidor do gateway, e nao conta.
func ended(err error) bool {
	var refused *protocol.PeerError
	return errors.As(err, &refused) && refused.Final && errors.Is(err, sealed.ErrUnopened)
}

// bare leva um pedido sem o TLS dos dois nos, mas nunca acredita numa recusa
// final que nao venha provada.
type bare struct {
	id, key string
	over    http.RoundTripper
}

func (b bare) RoundTrip(r *http.Request) (*http.Response, error) {
	out := r.Clone(r.Context())
	out.Header.Set(signing.HeaderChallenge, signing.NewChallenge())
	response, err := b.over.RoundTrip(out)
	if err == nil {
		signing.SettleRefusal(response, out.Header, b.id, b.key)
	}
	return response, err
}
