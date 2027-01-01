package reconcile

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/reverse"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"
)

func (s *Reconciler) syncPairing(ctx context.Context, p model.Pairing) bool {
	channels := netaddr.Ordered(p)
	switch {
	case p.ConfirmExpired(time.Now()):
		return s.expireConfirm(ctx, p, channels)
	case len(channels) == 0 && len(s.Ways.Channels(p)) == 0: // um celular nao se consulta: e ele que pergunta
		return false
	case strings.HasPrefix(p.LastError, model.NoticePending):
		return s.retryNotice(ctx, p, channels)
	}
	switch p.State {
	case model.StatePendingOut, model.StatePendingIn:
		return s.syncPending(ctx, p, channels)
	case model.StateConfirming:
		return s.syncConfirming(ctx, p, channels)
	case model.StateActive:
		return s.syncActive(ctx, p, channels)
	}
	return false
}

// syncActive copia o que o outro lado diz de um emparelhamento ativo. Tudo, o fim
// incluido, so conta com a assinatura dele: uma recusa ou uma resposta sem ela
// pode ser de quem esta no meio, e apenas deixa o no como «sem resposta».
func (s *Reconciler) syncActive(ctx context.Context, p model.Pairing, channels []string) bool {
	var remote protocol.StatusMessage
	err := s.CallPeer(ctx, p, "GET", "/"+p.ID+"/status", nil, &remote)
	if protocol.PeerGone(err) {
		err = fmt.Errorf("quem respondeu não provou ser o outro Bindnet, por isso o emparelhamento mantém-se; se ele já o apagou, revogue-o aqui (%w)", err)
	}
	if err == nil && remote.Fingerprint != p.PeerFingerprint {
		err = errors.New("o canal respondeu com outro servidor (fingerprint diferente)")
	}
	store.TouchContact(ctx, s.DB, p.ID, err)
	was := s.Reach.Set(p.ID, err != nil)
	if (err != nil) != was {
		s.reach(p, err == nil)
		if err != nil {
			s.Emit("📡 "+p.PeerName+" sem resposta", "O Bindnet emparelhado deixou de responder; os serviços dele ficam indisponíveis até voltar.", true)
		} else {
			s.Emit("✅ "+p.PeerName+" voltou", "O Bindnet emparelhado voltou a responder.", false)
		}
	}
	if err != nil {
		return false
	}
	s.Reach.Seen(p.ID, remote.Seen)
	switch remote.State {
	case model.StateRevokedLocal, model.StateRevokedRemote, model.StateCancelledLocal, model.StateCancelledRemote:
		_ = store.SetState(ctx, s.DB, p.ID, model.StateRevokedRemote, "")
		heard(p, "pairing_ended", map[string]any{"state": remote.State})
		s.Emit("🔌 Emparelhamento terminado", p.PeerName+" terminou o emparelhamento ("+remote.State+").", true)
		return true
	}
	if remote.State != model.StateActive {
		return false
	}
	if remote.Protocol >= signing.ProtocolVersion && p.SignatureVersion < signing.ProtocolVersion {
		_ = store.PinSignature(ctx, s.DB, p.ID, signing.ProtocolVersion) // falhar deixa para o proximo ciclo
	}
	if changed, err := media.SavePeerServices(ctx, s.DB, p.ID, remote.OfferMedia); err == nil && changed {
		s.Changed()
	}
	if changed, err := store.SetPeerOfferLocal(ctx, s.DB, p.ID, remote.OfferEnabled && remote.OfferLocal); err == nil && changed {
		s.Changed()
	}
	if changed, err := s.Relay.Heard(ctx, p, remote.Relay); err == nil && changed {
		s.Changed()
	}
	services, err := model.CleanServices(remote.OfferServices)
	if err != nil {
		return false
	}
	reshare, err := model.CleanReshare(remote.OfferReshare, services)
	if err != nil {
		return false
	}
	gateway := netaddr.NormalizeGateway(remote.Gateway)
	// Os canais anunciados substituem os guardados (os IPs mudam).
	channelsNow, caNow := slices.DeleteFunc(slices.Clone(p.Channels), reverse.IsChannel), p.PeerCA
	if announced := netaddr.WithoutOwn(netaddr.Clean(remote.Channels)); len(announced) > 0 {
		channelsNow = announced
	}
	if protocol.ValidCA(remote.CA) == nil {
		caNow = remote.CA
	}
	if remote.OfferEnabled == p.PeerOfferEnabled && strings.Join(services, ",") == strings.Join(p.PeerOfferServices, ",") && strings.Join(reshare, ",") == strings.Join(p.PeerOfferReshare, ",") &&
		sameTime(remote.ExpiresAt, p.PeerExpiresAt) && gateway == p.PeerGateway &&
		strings.Join(channelsNow, ",") == strings.Join(p.Channels, ",") && caNow == p.PeerCA {
		return false
	}
	s.Mu.Lock()
	defer s.Mu.Unlock()
	current, err := store.Get(ctx, s.DB, p.ID)
	if err != nil || current.State != model.StateActive {
		return false
	}
	current.PeerOfferEnabled, current.PeerOfferServices, current.PeerExpiresAt = remote.OfferEnabled, services, remote.ExpiresAt
	current.PeerOfferReshare = reshare
	current.Channels, current.PeerCA = channelsNow, caNow
	if gateway != "" || current.PeerGateway != "" {
		current.PeerGateway = gateway
	}
	if store.Save(ctx, s.DB, current) != nil {
		return false
	}
	before := p.PeerOfferServices
	if !p.PeerOfferEnabled {
		before = nil
	}
	after := services
	if !remote.OfferEnabled {
		after = nil
	}
	added, removed := diffServices(before, after)
	if len(added)+len(removed) > 0 {
		heard(p, "offer_changed", map[string]any{"added": strings.Join(added, ","), "removed": strings.Join(removed, ",")})
	}
	if len(added) > 0 {
		s.Emit("🔗 "+p.PeerName+" partilhou serviços", "Novo(s): "+strings.Join(added, ", "), true)
	} else if len(removed) > 0 {
		s.Emit("🔗 "+p.PeerName+" retirou serviços", "Retirado(s): "+strings.Join(removed, ", "), false)
	}
	return true
}
