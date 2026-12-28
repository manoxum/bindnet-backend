package access

import (
	"context"
	"errors"
	"slices"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/store"
)

// Uma ligacao que fica aberta (WebSocket, eventos) foi autorizada uma vez; aqui
// volta-se a conferir, para a cortar quando o acesso acaba.

// Held e o que se autorizou a uma ligacao que continua aberta.
type Held struct{ ID, Host, Medium, Origin string }

// Holds diz se o que se autorizou ainda vale. Com erro nao se sabe.
func (s *Gate) Holds(ctx context.Context, h Held) (bool, error) {
	if !s.MeshMode(ctx).CanSend() {
		return false, nil
	}
	p, err := store.Get(ctx, s.DB, h.ID)
	if errors.Is(err, model.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !p.Live(time.Now()) || !s.Offers(ctx, p, h.Host) || h.Origin != "" && !s.relayable(ctx, p, h.Host, h.Origin) {
		return false, nil
	}
	rules, err := media.Get(ctx, s.DB, h.ID)
	if err != nil || !allows(rules.Services, h.Medium) {
		return false, err
	}
	if p.Mobile { // o catalogo dele ja so tem o que existe
		return true, nil
	}
	exposed, err := s.exposed(ctx, p)
	return slices.ContainsFunc(exposed, func(name string) bool { return model.Covers(name, h.Host) }), err
}

// Granted e o que p pode usar agora por este meio, pelo nome.
func (s *Gate) Granted(ctx context.Context, p model.Pairing, medium string) ([]string, error) {
	rules, err := media.Get(ctx, s.DB, p.ID)
	if err != nil || !s.MeshMode(ctx).CanSend() || !allows(rules.Services, medium) {
		return nil, err
	}
	return s.exposed(ctx, p)
}

// exposed sao os servicos oferecidos a p que continuam expostos: tirar um da malha
// nao muda a oferta.
func (s *Gate) exposed(ctx context.Context, p model.Pairing) ([]string, error) {
	if !p.OfferEnabled || len(p.OfferServices) == 0 && !p.OfferAll {
		return nil, nil
	}
	names, err := s.Exposed(ctx)
	if err != nil || p.OfferAll {
		return names, err
	}
	return slices.DeleteFunc(names, func(name string) bool { return !slices.Contains(p.OfferServices, name) }), nil
}
