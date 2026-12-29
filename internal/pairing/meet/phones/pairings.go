package phones

import (
	"context"
	"database/sql"
	"maps"
	"net/netip"
	"slices"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/store"
)

// Reload passa a ouvir os telefones de ids cujo emparelhamento ainda vale (ou esta por
// confirmar) e aceita a internet direta. Devolve os que ja acabaram, para se esquecerem.
func (b *Book) Reload(ctx context.Context, db *sql.DB, ids map[string]netip.AddrPort) []string {
	if len(ids) == 0 {
		b.Load(nil)
		return nil
	}
	all, err := store.List(ctx, db)
	if err != nil {
		return nil
	}
	shared, alive := map[string]string{}, map[string]bool{}
	for _, p := range all {
		if _, ours := ids[p.ID]; !ours || !p.Mobile || !open(p) {
			continue
		}
		alive[p.ID] = true
		if Allowed(ctx, db, p.ID) {
			shared[p.ID] = p.SharedKey
		}
	}
	b.Load(shared)
	return slices.DeleteFunc(slices.Collect(maps.Keys(ids)), func(id string) bool { return alive[id] })
}

// Wanted: este telefone tem um emparelhamento em vigor ou a meio.
func Wanted(ctx context.Context, db *sql.DB, fingerprint string) (bool, error) {
	all, err := store.List(ctx, db)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(all, func(p model.Pairing) bool { return p.Mobile && p.PeerFingerprint == fingerprint && open(p) }), nil
}

// open: em vigor, ou um pedido que ainda se pode concluir.
func open(p model.Pairing) bool {
	now := time.Now()
	return p.Live(now) || p.State == model.StatePendingIn || p.State == model.StateConfirming && !p.ConfirmExpired(now)
}

// Allowed: o dono aceita a internet direta em alguma sessao com este.
func Allowed(ctx context.Context, db *sql.DB, id string) bool {
	rules, err := media.Get(ctx, db, id)
	return err == nil && slices.Contains(slices.Concat(rules.Services, rules.Control, rules.Display), media.P2P)
}
