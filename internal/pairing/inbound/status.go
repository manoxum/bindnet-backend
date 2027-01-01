package inbound

import (
	"context"
	"net"
	"net/http"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/respond"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"
)

// Status responde ao outro lado: so o estado a quem nao prova a chave; a quem a
// prova, assinado, tambem depois de acabar (e assim que o outro o fica a saber), e
// enquanto ativo a oferta, a validade e o gateway deste no.
func (s *Inbound) Status(ctx context.Context, r *http.Request, id string) (protocol.StatusMessage, model.Pairing, bool, int) {
	p, err := store.Get(ctx, s.DB, id)
	if err != nil {
		return protocol.StatusMessage{}, p, false, http.StatusNotFound
	}
	me, _ := s.Identity(ctx)
	message := protocol.StatusMessage{State: p.State, Fingerprint: me.Fingerprint}
	if !protocol.Verified(r, p, nil) {
		return message, p, false, http.StatusOK
	}
	message.Protocol, message.Role, message.Confirmed = signing.ProtocolVersion, p.OwnRole(), p.Handshake.Here
	message.Seen = seenFrom(r)
	if !node.IsByOpened(r.Context()) && s.Tunnels.Medium(protocol.RequestSource(r), r.Header.Get("X-Original-Port")) == "" {
		s.Reach.Heard(p.ID)
	}
	if r.Header.Get(signing.HeaderProof) != "" && p.SignatureVersion < signing.ProtocolVersion {
		_ = store.PinSignature(ctx, s.DB, p.ID, signing.ProtocolVersion) // falhar deixa para o proximo
	}
	if p.State == model.StateActive {
		if p.Mobile { // o celular nao e consultado: este e o unico sinal de vida
			store.TouchContact(ctx, s.DB, p.ID, nil)
		}
		message.OfferEnabled, message.OfferServices, message.OfferReshare, message.ExpiresAt, message.Gateway = p.OfferEnabled, p.OfferServices, p.OfferReshare, p.ExpiresAt, me.Gateway
		message.OfferLocal = p.OfferEnabled && p.OfferAll && p.OfferLocal
		if p.OfferAll {
			if message.OfferServices, err = s.Offerable(ctx, p, true, nil); err != nil {
				return protocol.StatusMessage{}, p, false, http.StatusServiceUnavailable // calar parecia retirar tudo
			}
		}
		if !s.MeshMode(ctx).CanSend() {
			// A malha deste no nao envia: o outro ve que nada e oferecido
			// (os termos guardados ficam, voltam quando o envio religar).
			message.OfferEnabled, message.OfferLocal, message.OfferServices, message.OfferReshare = false, false, []string{}, []string{}
		}
		if rules, err := media.Get(ctx, s.DB, p.ID); err == nil {
			// O app antigo ignora o nome novo; um Bindnet antigo nao (media.Offered).
			message.OfferMedia = media.Offered(rules.Services, p.Mobile || r.Header.Get(protocol.HeaderMedia) == protocol.MediaKnown)
		}
		// Calar a repartilha por uma falha daqui faria deste no um antigo, e o
		// outro largava tudo: falhar deixa-o com o que ja sabia.
		if message.Relay, err = s.Relay.MessageFor(ctx, p); err != nil {
			return protocol.StatusMessage{}, p, false, http.StatusServiceUnavailable
		}
		message.Channels, message.CA = protocol.AnnouncedChannels(ctx, me), me.CA
	}
	return message, p, true, http.StatusOK
}

// seenFrom e o endereco de quem pergunta; "" quando o que se ve e deste computador ou
// de uma ponte dos contentores, que nada dizem dele.
func seenFrom(r *http.Request) string {
	source := protocol.RequestSource(r)
	if ip := net.ParseIP(source); ip == nil || netaddr.IsHostOwn(ip) || media.Bridge(source) {
		return ""
	}
	return source
}

// writeSignedStatus responde ao status, assinado quando o pedido tambem veio.
func writeSignedStatus(w http.ResponseWriter, r *http.Request, message protocol.StatusMessage, p model.Pairing, signed bool) {
	if signed {
		protocol.WriteSigned(w, r, p, message)
		return
	}
	respond.JSON(w, http.StatusOK, message)
}
