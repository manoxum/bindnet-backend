package relay

import (
	"context"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/store"
)

// Link e um repasse deste no (B): a quem (To), de quem (Owner) e que servico.
// Reason vazio quer dizer que vale agora; senao diz porque esta parado.
type Link struct {
	Offer
	To, Owner model.Pairing
	Reason    string
}

const (
	reasonOwnerGone = "O emparelhamento com o dono do serviço terminou ou expirou."
	reasonOwnerOld  = "O Bindnet do dono é antigo e não saberia que o acesso é a favor de outro. Atualize-o."
	reasonWithdrawn = "O dono já não deixa repartilhar este serviço."
	reasonToGone    = "O emparelhamento com este Bindnet expirou."
	reasonToExpired = "A validade dos serviços para este Bindnet acabou."
	reasonMeshOff   = "O modo da malha deste Bindnet não está nos dois sentidos."
)

// ownerReason diz porque o servico de owner nao pode ser repassado; vazio = pode.
func ownerReason(owner model.Pairing, said map[string]Said, service string, now time.Time) string {
	switch {
	case !owner.Live(now) || owner.Mobile:
		return reasonOwnerGone
	case !model.PeerReshares(owner, service):
		return reasonWithdrawn
	case !said[owner.ID].Aware:
		return reasonOwnerOld
	}
	return ""
}

// resolve confere uma escolha contra o estado de agora.
func resolve(o Offer, pairings []model.Pairing, said map[string]Said, now time.Time) Link {
	link := Link{Offer: o, Reason: reasonOwnerGone}
	for _, p := range pairings {
		if p.State != model.StateActive {
			continue
		}
		if p.ID == o.PairingID {
			link.To = p
		}
		if p.PeerFingerprint == o.OwnerFingerprint {
			link.Owner = p
		}
	}
	if link.Owner.ID != "" {
		link.Reason = ownerReason(link.Owner, said, o.Service, now)
	}
	// Um celular nunca e destino, e ninguem recebe de volta o que e seu.
	if !link.To.Live(now) || link.To.Mobile || link.To.PeerFingerprint == o.OwnerFingerprint {
		link.Reason = reasonToGone
	} else if until := link.To.OfferExpiresAt; until != nil && !now.Before(*until) {
		link.Reason = reasonToExpired
	}
	return link
}

// Until encurta limit para a primeira validade do repasse que acabar.
func (l Link) Until(limit time.Time) time.Time {
	for _, end := range []*time.Time{l.To.EffectiveExpiry(), l.To.OfferExpiresAt, l.Owner.EffectiveExpiry()} {
		if end != nil && end.Before(limit) {
			limit = *end
		}
	}
	return limit
}

// Links devolve todas as escolhas deste no e o estado de cada uma.
func (s *Relay) Links(ctx context.Context) ([]Link, error) {
	offers, err := listOffers(ctx, s.DB)
	if err != nil || len(offers) == 0 {
		return nil, err
	}
	pairings, err := store.List(ctx, s.DB)
	if err != nil {
		return nil, err
	}
	said, err := listSaid(ctx, s.DB)
	if err != nil {
		return nil, err
	}
	mode, now := s.MeshMode(ctx), time.Now()
	links := make([]Link, 0, len(offers))
	for _, o := range offers {
		link := resolve(o, pairings, said, now)
		if link.Reason == "" && !(mode.CanSend() && mode.CanReceive()) {
			link.Reason = reasonMeshOff
		}
		links = append(links, link)
	}
	return links, nil
}

// Find devolve o repasse que da a pairingID acesso a host. O dono tem de deixar
// repartilhar o proprio host, e nao so algum nome vizinho.
func (s *Relay) Find(ctx context.Context, pairingID, host, ownerFingerprint string) (Link, bool, error) {
	links, err := s.Links(ctx)
	if err != nil {
		return Link{}, false, err
	}
	for _, link := range links {
		if link.Reason == "" && link.PairingID == pairingID && link.OwnerFingerprint == ownerFingerprint &&
			model.Covers(link.Service, host) && model.PeerReshares(link.Owner, host) {
			return link, true, nil
		}
	}
	return Link{}, false, nil
}
