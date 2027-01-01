package actions

import (
	"context"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/store"
)

// UseLocalNames escolhe os servicos do outro que aqui se abrem tambem como *.<dominio
// local>; auto diz se os de quem da tudo nascem sozinhos (nil: fica como esta). So diz respeito a este lado: nada se envia.
func (s *Actions) UseLocalNames(ctx context.Context, id string, names []string, auto *bool) (model.Pairing, error) {
	cleaned, err := model.CleanServices(names)
	if err != nil {
		return model.Pairing{}, err
	}
	s.Mu.Lock()
	defer s.Mu.Unlock()
	p, err := store.Get(ctx, s.DB, id)
	if err != nil {
		return p, err
	}
	if len(cleaned) > 0 && (p.State != model.StateActive || p.Mobile) {
		return p, model.ErrConflict
	}
	if auto != nil {
		p.LocalNamesOff = !*auto
	}
	if err := store.SetLocalNames(ctx, s.DB, id, cleaned, p.LocalNamesOff); err != nil {
		return p, err
	}
	s.Changed()
	return store.Get(ctx, s.DB, id)
}
