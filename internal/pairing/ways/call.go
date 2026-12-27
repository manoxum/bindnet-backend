package ways

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/signing"
)

// Call faz o mesmo que protocol.CallPeer, a qualquer altura do emparelhamento, e
// vai cifrado sempre que ja se sabe a quem: com a CA do outro no e a chave
// partilhada, nada segue em HTTP simples nem fica a vista do gateway. Antes disso
// (pedido, recusa) nao ha com que o cifrar. key vazia nao assina.
func (w *Ways) Call(ctx context.Context, p model.Pairing, panelPort, method, suffix string, body any, key string, out any) error {
	channels := netaddr.Ordered(p)
	if len(channels) == 0 {
		return errors.New("nenhum canal conhecido para o outro Bindnet")
	}
	var failures []string
	var refusal error
	for _, channel := range channels {
		err := w.CallAt(ctx, p, channel, panelPort, method, suffix, body, key, out)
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
func (w *Ways) CallAt(ctx context.Context, p model.Pairing, channel, panelPort, method, suffix string, body any, key string, out any) error {
	plain := func() error {
		target := netaddr.Base(channel, panelPort)
		if target == "" {
			return fmt.Errorf("canal inválido: %s", channel)
		}
		return protocol.CallBase(ctx, bare{p.ID, key}, target, method, suffix, body, p.ID, key, out)
	}
	if key == "" || p.PeerCA == "" {
		return plain()
	}
	p.SharedKey = key // ao aceitar, ainda nao esta guardada
	gateway := strings.HasPrefix(channel, "https://")
	if gateway && p.State == model.StatePendingIn {
		return plain() // o outro no so conhece a chave depois de ler esta mensagem
	}
	open := w.lan
	if gateway {
		open = w.gateway
	}
	line, err := open(p, channel)
	if err != nil {
		return err
	}
	err = protocol.CallBase(ctx, line, base, method, suffix, body, p.ID, key, out)
	if gateway && errors.Is(err, ErrOld) {
		// Os avisos vao assinados e nao levam segredos; sem eles nem uma revogacao
		// chegava a um no antigo. Quem ja mostrou ser novo nunca chega aqui.
		log.Printf("[backend] emparelhamento %s: %s e antigo; o aviso segue pelo gateway so com assinatura", p.ID, p.PeerName)
		return plain()
	}
	return err
}

// bare leva um pedido sem o TLS dos dois nos, mas nunca acredita numa recusa
// final que nao venha provada.
type bare struct{ id, key string }

func (b bare) RoundTrip(r *http.Request) (*http.Response, error) {
	out := r.Clone(r.Context())
	out.Header.Set(signing.HeaderChallenge, signing.NewChallenge())
	response, err := http.DefaultTransport.RoundTrip(out)
	if err == nil {
		signing.SettleRefusal(response, out.Header, b.id, b.key)
	}
	return response, err
}
