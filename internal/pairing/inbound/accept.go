package inbound

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing/agree"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"
)

// Accept recebe a aceitacao de um pedido enviado por este no e devolve o numero do
// compromisso. A chave vem na propria mensagem, por isso a assinatura so diz que
// ninguem a mudou depois: quem a mandou, dizem-no as pessoas ao comparar o codigo.
// Ate la nada fica ativo.
func (s *Inbound) Accept(ctx context.Context, r *http.Request, id string, body []byte) (model.Pairing, int, error) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	p, err := store.Get(ctx, s.DB, id)
	if err != nil {
		return p, http.StatusNotFound, err
	}
	if p.State != model.StatePendingOut {
		return p, http.StatusConflict, model.ErrConflict
	}
	var m protocol.AcceptMessage
	if err := json.Unmarshal(body, &m); err != nil {
		return p, http.StatusBadRequest, errors.New("corpo inválido")
	}
	if err := protocol.ValidateAccept(&m); errors.Is(err, model.ErrOldPeer) {
		store.TouchContact(ctx, s.DB, p.ID, err) // quem pediu ve porque nao avanca
		return p, http.StatusUpgradeRequired, err
	} else if err != nil {
		return p, http.StatusBadRequest, err
	}
	if m.Fingerprint != p.PeerFingerprint {
		return p, http.StatusForbidden, errors.New("a aceitação veio de outro Bindnet")
	}
	if p.Mobile { // so consome: nao oferece nada nem recebe ligacoes
		m.OfferEnabled, m.OfferServices, m.OfferReshare, m.Gateway, m.Channels = false, []string{}, []string{}, "", nil
	}
	shared, err := signing.DeriveSharedKey(p.PrivateKey, m.PublicKey)
	if err != nil {
		return p, http.StatusBadRequest, err
	}
	p.SharedKey, p.SignatureVersion = shared, signing.ProtocolVersion
	if !protocol.Verified(r, p, body) {
		return p, http.StatusUnauthorized, errors.New("assinatura inválida")
	}
	if m.OfferEnabled && !p.PeerOfferEnabled {
		return p, http.StatusBadRequest, errors.New("este Bindnet não pediu para usar os serviços do outro")
	}
	if m.Consume && !p.OfferEnabled {
		return p, http.StatusBadRequest, errors.New("este Bindnet não oferece serviços")
	}
	me, err := s.Identity(ctx)
	if err != nil {
		return p, http.StatusServiceUnavailable, err
	}
	now := time.Now()
	p.PeerPublicKey, p.PeerCA, p.PeerName = m.PublicKey, m.CA, m.NodeName
	issuer, receiver := agree.Parties(p, me, m.Nonce)
	p.Handshake.Code = signing.Code(p.ID, issuer, receiver)
	p.Confirming(now)
	if m.Gateway != "" {
		p.PeerGateway = m.Gateway
	}
	p.Channels = netaddr.Merge(p.Channels, netaddr.WithoutOwn(m.Channels))
	p.PeerOfferEnabled, p.PeerOfferServices, p.PeerOfferReshare, p.PeerExpiresAt = m.OfferEnabled, m.OfferServices, m.OfferReshare, m.ExpiresAt
	if !m.Consume {
		p.OfferEnabled, p.OfferAll, p.OfferServices = false, false, []string{}
	}
	p.LastContactAt, p.LastError = &now, ""
	if err := store.Save(ctx, s.DB, p); err != nil {
		return p, http.StatusInternalServerError, err
	}
	s.Emit("🤝 Confirme o código", p.PeerName+" aceitou. Compare o código nos dois lados e confirme em Bindnets.", true)
	return p, http.StatusOK, nil
}
