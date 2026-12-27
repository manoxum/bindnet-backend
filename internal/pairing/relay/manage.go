package relay

import (
	"context"
	"errors"
	"fmt"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/store"
)

// Choice e um servico de outro no que este pode repassar. Blocked diz porque
// agora nao pode; vazio = pode.
type Choice struct {
	Service          string `json:"service"`
	OwnerFingerprint string `json:"ownerFingerprint"`
	Owner            string `json:"owner"`
	Blocked          string `json:"blocked,omitempty"`
}

// Choices lista o que os outros donos deixam este no repartilhar.
func (s *Relay) Choices(ctx context.Context) ([]Choice, error) {
	live, err := s.Live(ctx)
	if err != nil {
		return nil, err
	}
	said, err := listSaid(ctx, s.DB)
	if err != nil {
		return nil, err
	}
	now, choices := time.Now(), []Choice{}
	for _, owner := range live {
		if owner.Mobile || !owner.PeerOfferEnabled {
			continue
		}
		for _, service := range owner.PeerOfferReshare {
			choices = append(choices, Choice{Service: service, OwnerFingerprint: owner.PeerFingerprint, Owner: owner.PeerName, Blocked: ownerReason(owner, said, service, now)})
		}
	}
	return choices, nil
}

// Set troca o que este no repassa a um par. So entra o que o dono deixa agora.
func (s *Relay) Set(ctx context.Context, id string, wanted []Choice) error {
	if len(wanted) > maxEntries {
		return errors.New("serviços demais a repassar")
	}
	s.Mu.Lock()
	defer s.Mu.Unlock()
	p, err := store.Get(ctx, s.DB, id)
	if err != nil {
		return err
	}
	if p.Mobile || !p.Live(time.Now()) {
		return model.ErrConflict
	}
	choices, err := s.Choices(ctx)
	if err != nil {
		return err
	}
	offers, seen := []Offer{}, map[string]bool{}
	for _, want := range wanted {
		if seen[want.Service] {
			return fmt.Errorf("%s aparece duas vezes: escolha de que dono o quer repassar", want.Service)
		}
		seen[want.Service] = true
		if want.OwnerFingerprint == p.PeerFingerprint {
			return fmt.Errorf("%s já é deste Bindnet", want.Service)
		}
		if reason := blocked(choices, want); reason != "" {
			return fmt.Errorf("%s: %s", want.Service, reason)
		}
		offers = append(offers, Offer{PairingID: p.ID, Service: want.Service, OwnerFingerprint: want.OwnerFingerprint})
	}
	if err := replaceOffers(ctx, s.DB, p.ID, offers); err != nil {
		return err
	}
	s.Changed()
	return nil
}

func blocked(choices []Choice, want Choice) string {
	for _, choice := range choices {
		if choice.Service == want.Service && choice.OwnerFingerprint == want.OwnerFingerprint {
			return choice.Blocked
		}
	}
	return reasonWithdrawn
}

// Stop deixa ja de repassar um servico a um par; as ligacoes abertas caem.
func (s *Relay) Stop(ctx context.Context, id, service string) error {
	if !protocol.UUIDPattern.MatchString(id) {
		return model.ErrNotFound
	}
	s.Mu.Lock()
	defer s.Mu.Unlock()
	removed, err := deleteOffer(ctx, s.DB, id, service)
	if err != nil {
		return err
	}
	if !removed {
		return model.ErrNotFound
	}
	s.Changed()
	return nil
}

// Target e um no que usa um servico deste (C) por intermedio de Via.
type Target struct {
	Via         model.Pairing
	Service     string
	Node        string
	Fingerprint string
}

// Targets e o que os pares disseram repassar dos servicos deste no.
func (s *Relay) Targets(ctx context.Context) ([]Target, error) {
	live, err := s.Live(ctx)
	if err != nil {
		return nil, err
	}
	said, err := listSaid(ctx, s.DB)
	if err != nil {
		return nil, err
	}
	targets := []Target{}
	for _, via := range live {
		for _, item := range said[via.ID].Targets {
			if via.Reshares(item.Service) {
				targets = append(targets, Target{Via: via, Service: item.Service, Node: item.Node, Fingerprint: item.Fingerprint})
			}
		}
	}
	return targets, nil
}
