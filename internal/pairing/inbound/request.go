package inbound

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing/mobile"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/path"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"
)

// receiveRequest guarda um pedido recebido como pendente.
func (s *Inbound) Request(ctx context.Context, remoteIP string, m protocol.RequestMessage) (protocol.IdentityMessage, int, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if err := protocol.ValidateRequest(&m); errors.Is(err, model.ErrOldPeer) {
		return protocol.IdentityMessage{}, http.StatusUpgradeRequired, err
	} else if err != nil {
		return protocol.IdentityMessage{}, http.StatusBadRequest, err
	}
	me, err := s.Identity(ctx)
	if err != nil {
		return protocol.IdentityMessage{}, http.StatusServiceUnavailable, err
	}
	if m.Fingerprint == me.Fingerprint {
		return protocol.IdentityMessage{}, http.StatusConflict, errors.New("pedido do próprio Bindnet")
	}
	if active, err := s.ActiveWith(ctx, m.Fingerprint); err != nil || active {
		return protocol.IdentityMessage{}, http.StatusConflict, errors.New("já existe um emparelhamento ativo com este Bindnet; revogue-o antes de pedir outro")
	}
	secret := ""
	if m.InviteProof != "" {
		// Com o QR nao ha codigo a comparar: a prova confere ou o pedido nao entra.
		phone, ok := signing.Party{PublicKey: m.PublicKey, Fingerprint: m.Fingerprint, CA: m.CA}, false
		if secret, ok = s.Invites.Take(m.ID, phone, m.InviteProof, time.Now()); !ok || !m.Mobile {
			return protocol.IdentityMessage{}, http.StatusForbidden, errors.New("este QR já foi usado ou passou do prazo; mostre um novo no computador")
		}
	}
	if err := store.SupersedeIncoming(ctx, s.DB, m.Fingerprint); err != nil {
		return protocol.IdentityMessage{}, http.StatusInternalServerError, err
	}
	if count, err := store.CountPendingIn(ctx, s.DB); err != nil || count >= maxPendingIn {
		return protocol.IdentityMessage{}, http.StatusTooManyRequests, errors.New("pedidos pendentes demais neste Bindnet")
	}
	if m.Mobile {
		mobile.ConsumeOnly(&m)
	}
	p := model.Pairing{ID: m.ID, Role: model.RoleReceiver, State: model.StatePendingIn, PeerFingerprint: m.Fingerprint, PeerName: m.NodeName,
		Channels: []string{}, PeerGateway: m.Gateway, PeerCA: m.CA, PeerPublicKey: m.PublicKey,
		OfferEnabled: m.Consume, OfferServices: []string{}, PeerOfferEnabled: m.OfferEnabled,
		PeerOfferServices: m.OfferServices, PeerOfferReshare: m.OfferReshare, PeerExpiresAt: m.ExpiresAt, Mobile: m.Mobile,
		Handshake: model.Handshake{Commitment: m.Commitment, Invite: secret,
			Way: path.Received(m.Way, cmp.Or(path.Arrived(ctx), path.Source(remoteIP)))}}
	// Pelo gateway o IP visto e o do proxy deste no: nao e canal do outro.
	// Um celular nao recebe ligacoes: o IP dele nunca e canal.
	if ip := net.ParseIP(remoteIP); ip != nil && !netaddr.IsHostOwn(ip) && !m.Mobile {
		p.Channels = []string{net.JoinHostPort(remoteIP, m.DiscoverPort)}
	}
	p.Channels = netaddr.Merge(p.Channels, netaddr.WithoutOwn(m.Channels))
	now := time.Now()
	p.LastContactAt = &now
	if _, err := store.Get(ctx, s.DB, p.ID); err == nil {
		return protocol.IdentityMessage{}, http.StatusConflict, errors.New("pedido repetido")
	}
	if err := store.Save(ctx, s.DB, p); err != nil {
		return protocol.IdentityMessage{}, http.StatusInternalServerError, err
	}
	p.Handshake.Way.Record("pedido recebido")
	if m.Mobile && m.Wish.Valid() {
		s.Wishes.Keep(p.ID, *m.Wish)
	}
	if m.Mobile && s.PhoneAsked != nil {
		s.PhoneAsked(p.ID)
	}
	s.Emit("🤝 Pedido de emparelhamento", p.PeerName+" quer emparelhar com este Bindnet. Aceite ou recuse em Bindnets.", true)
	answer := me.Public() // o nome de um no escondido so segue na aceitacao
	answer.Protocol = signing.ProtocolVersion
	return answer, http.StatusOK, nil
}
