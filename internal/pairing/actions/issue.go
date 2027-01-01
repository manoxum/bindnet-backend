package actions

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/agree"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/path"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/reverse"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"
)

// Issue envia um pedido de emparelhamento para o endereco indicado. extra sao
// os outros canais do mesmo Bindnet (da busca na rede): os diretos e o
// gateway Pangolin ficam guardados e usados por ordem.
func (s *Actions) Issue(ctx context.Context, address string, extra []string, terms model.Terms) (model.Pairing, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	channel := netaddr.NormalizeChannel(address)
	if channel == "" {
		return model.Pairing{}, errors.New("use o ID do outro Bindnet ou, na opção avançada, IP:porta ou o endereço https:// do gateway")
	}
	if err := terms.Validate(); err != nil {
		return model.Pairing{}, err
	}
	me, err := s.Identity(ctx)
	if err != nil {
		return model.Pairing{}, err
	}
	private, public, err := signing.NewKeyPair()
	if err != nil {
		return model.Pairing{}, err
	}
	p := model.Pairing{ID: model.NewID(), Role: model.RoleIssuer, State: model.StatePendingOut, PrivateKey: private, PublicKey: public,
		OfferEnabled: terms.OfferEnabled, OfferServices: terms.OfferServices, OfferReshare: terms.OfferReshare, PeerOfferEnabled: terms.Consume, OfferAll: terms.OfferAll, OfferExpiresAt: terms.OfferExpiresAt,
		PeerOfferServices: []string{}, ExpiresAt: terms.ExpiresAt, Channels: []string{}}
	if terms.OfferServices, err = s.Offerable(ctx, p, terms.OfferAll, terms.OfferServices); err != nil {
		return model.Pairing{}, err
	}
	for _, item := range append([]string{channel}, extra...) {
		item = netaddr.NormalizeChannel(item)
		switch {
		case item == "":
		case strings.HasPrefix(item, "https://"):
			if p.PeerGateway == "" {
				p.PeerGateway = item
			}
		default:
			p.Channels = netaddr.Merge(p.Channels, []string{item})
		}
	}
	p.Handshake.Nonce = signing.NewNonce(signing.NonceSize)
	mine, _ := agree.Parties(p, me, "")
	p.Handshake.Commitment = signing.Commitment(p.ID, mine)
	log := path.From(ctx)
	if log == nil { // sem procura antes: o tempo conta daqui
		log = path.New()
		ctx = path.With(ctx, log)
	}
	peer, err := s.sendRequest(ctx, p, me, terms)
	p.Handshake.Way = log.Way()
	if err != nil {
		p.Handshake.Way.Record("pedido não entregue")
		if netaddr.OnInternet(channel) && protocol.PeerStatus(err) == 0 {
			return model.Pairing{}, fmt.Errorf("%w (%v)", netaddr.ErrInternetAddress, err)
		}
		return model.Pairing{}, err
	}
	if !protocol.FingerprintPattern.MatchString(peer.Fingerprint) {
		return model.Pairing{}, errors.New("o outro Bindnet não devolveu uma identidade válida")
	}
	if peer.Fingerprint == me.Fingerprint {
		return model.Pairing{}, errors.New("este endereço é o próprio Bindnet")
	}
	if peer.Protocol < signing.ProtocolVersion {
		// Guardou o pedido, mas nunca o podia concluir: retira-se.
		_ = s.CallPeer(ctx, p, "POST", "/"+p.ID+"/cancel", nil, nil)
		return model.Pairing{}, model.ErrOldPeer
	}
	p.Handshake.Way.Record("pedido enviado")
	p.PeerFingerprint, p.PeerName = peer.Fingerprint, pendingName(peer.NodeName, channel)
	if err := store.SupersedePending(ctx, s.DB, p.PeerFingerprint); err != nil {
		return model.Pairing{}, err
	}
	now := time.Now()
	p.LastContactAt = &now
	return p, store.Save(ctx, s.DB, p)
}

// pendingName e o nome do outro ate a aceitacao, que traz o verdadeiro. Um no
// com a localizacao desligada nao o diz antes: mostra-se o endereco escrito.
// Um anuncio (ver behind) nao e um endereco: fica vazio.
func pendingName(said, channel string) string {
	if name := model.CleanName(said); name != "" || reverse.IsChannel(channel) {
		return name
	}
	if address, err := url.Parse(channel); err == nil && address.Scheme == "https" {
		return address.Hostname()
	}
	host, _, err := net.SplitHostPort(channel)
	if err != nil {
		return ""
	}
	return model.CleanName(host)
}
