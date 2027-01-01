package mobile

import (
	"context"
	"errors"
	"net"
	"time"

	"bindnet/backend/internal/pairing/agree"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/path"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"
)

// Emparelhamento comecado no computador: o app Android, aberto e ainda sem
// computador, atende na rede local (PhonePort) a busca e um pedido. Segue o
// protocolo entre Bindnets (este no emite, o celular aceita com POST
// /{id}/accept), por isso os termos sao escolhidos aqui, ao pedir.

// IssueToPhone pede a um celular encontrado que se emparelhe com este
// computador, ja com os servicos que lhe liberta.
func (s *Phones) IssueToPhone(ctx context.Context, address, fingerprint string, terms model.Terms) (model.Pairing, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	host, _, err := net.SplitHostPort(address)
	if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsPrivate() {
		return model.Pairing{}, errors.New("endereço do celular inválido")
	}
	terms.OfferEnabled, terms.Consume, terms.OfferReshare = true, false, nil
	if err := terms.Validate(); err != nil {
		return model.Pairing{}, err
	}
	me, err := s.Identity(ctx)
	if err != nil {
		return model.Pairing{}, err
	}
	if active, err := s.ActiveWith(ctx, fingerprint); err != nil {
		return model.Pairing{}, err
	} else if active {
		return model.Pairing{}, errors.New("este celular já está emparelhado aqui; revogue esse emparelhamento antes de pedir outro")
	}
	private, public, err := signing.NewKeyPair()
	if err != nil {
		return model.Pairing{}, err
	}
	p := model.Pairing{ID: model.NewID(), Role: model.RoleIssuer, State: model.StatePendingOut, PrivateKey: private, PublicKey: public, Mobile: true,
		OfferEnabled: true, OfferAll: terms.OfferAll, OfferServices: terms.OfferServices, PeerOfferServices: []string{}, ExpiresAt: terms.ExpiresAt, OfferExpiresAt: terms.OfferExpiresAt, Channels: []string{}}
	offered, err := s.Offerable(ctx, p, terms.OfferAll, terms.OfferServices)
	if err != nil {
		return model.Pairing{}, err
	}
	p.Handshake.Nonce = signing.NewNonce(signing.NonceSize)
	mine, _ := agree.Parties(p, me, "")
	p.Handshake.Commitment = signing.Commitment(p.ID, mine)
	// Como no QR, os canais seguem mesmo com a localizacao desligada: pedir a
	// este celular e um ato explicito do dono.
	message := protocol.RequestMessage{ID: p.ID, Fingerprint: me.Fingerprint, NodeName: me.NodeName, Gateway: me.Gateway, DiscoverPort: me.DiscoverPort,
		Channels: hostChannels(ctx, me), Commitment: p.Handshake.Commitment, PublicKey: public, CA: me.CA, OfferEnabled: true, OfferServices: offered, ExpiresAt: terms.ExpiresAt}
	log := path.New()
	log.Begin(path.LAN)
	message.Way = log.As(path.LAN)
	var phone protocol.IdentityMessage
	if err := protocol.CallChannel(ctx, net.JoinHostPort(host, DialPort), DialPort, "POST", "/inbox", message, p, &phone); err != nil {
		var refused *protocol.PeerError
		if errors.As(err, &refused) {
			return model.Pairing{}, err
		}
		return model.Pairing{}, errors.New("o celular não respondeu: mantenha o app aberto no ecrã inicial e procure de novo")
	}
	if !protocol.FingerprintPattern.MatchString(phone.Fingerprint) || phone.Fingerprint != fingerprint {
		return model.Pairing{}, errors.New("respondeu outro celular neste endereço; procure de novo")
	}
	if phone.Protocol < signing.ProtocolVersion {
		return model.Pairing{}, errors.New("o app deste celular é antigo e não sabe confirmar o código; atualize-o e volte a pedir")
	}
	log.Use(path.LAN)
	p.Handshake.Way = log.Way()
	p.Handshake.Way.Record("pedido enviado ao celular")
	p.PeerFingerprint, p.PeerName = phone.Fingerprint, model.CleanName(phone.NodeName)
	if err := store.SupersedePending(ctx, s.DB, p.PeerFingerprint); err != nil {
		return model.Pairing{}, err
	}
	now := time.Now()
	p.LastContactAt = &now
	return p, store.Save(ctx, s.DB, p)
}
