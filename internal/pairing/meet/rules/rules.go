// Package rules diz o que o dono aceita que va por uma ligacao entre dois nos sem gateway: a
// direta conta como internet direta; a que passa por outros nos da malha, como gateway, que
// tambem e um servidor de outrem pelo meio.
package rules

import (
	"context"
	"database/sql"
	"io"
	"net/netip"
	"slices"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/store"
)

// Medium e o meio por que conta uma ligacao.
func Medium(relayed bool) string {
	if relayed {
		return media.Gateway
	}
	return media.P2P
}

// Accepts: o dono aceita medium em alguma sessao com este no.
func Accepts(ctx context.Context, db *sql.DB, id, medium string) bool {
	rules, err := media.Get(ctx, db, id)
	return err == nil && slices.Contains(slices.Concat(rules.Services, rules.Control, rules.Display), medium)
}

// Ask procura um ID pela malha (ver byid.Finder.Via).
type Ask = func(context.Context, string, netip.AddrPort) (io.ReadWriteCloser, netip.AddrPort, bool, error)

// Across e ask, a respeitar o que o dono aceita com esse no; nil sem ela.
func Across(db *sql.DB, ask Ask) Ask {
	if ask == nil {
		return nil
	}
	return func(ctx context.Context, id string, own netip.AddrPort) (io.ReadWriteCloser, netip.AddrPort, bool, error) {
		stream, at, relays, err := ask(ctx, id, own)
		return stream, at, relays && Relays(ctx, db, id), err
	}
}

// Relays: nenhum acordo com quem tem este ID recusa as ligacoes que passam por outros.
func Relays(ctx context.Context, db *sql.DB, id string) bool {
	all, err := store.List(ctx, db)
	for _, p := range all {
		if !p.Mobile && p.Live(time.Now()) && bindnetid.Of(p.PeerFingerprint) == id && !Accepts(ctx, db, p.ID, media.Gateway) {
			return false
		}
	}
	return err == nil
}

// Presents: o dono aceita medium na sessao que por aqui se apresenta. A ligacao de
// apresentacao tambem leva dados pelo outro meio da internet quando se aceita: uma sessao que
// so aceite esse nao pode vir por aqui.
func Presents(ctx context.Context, db *sql.DB, id, suffix, medium string) bool {
	rules, err := media.Get(ctx, db, id)
	if err != nil {
		return false
	}
	if suffix == "/services" {
		return slices.Contains(rules.Services, medium)
	}
	other := media.Gateway
	if medium == media.Gateway {
		other = media.P2P
	}
	accepted := false
	for _, one := range [][]string{rules.Control, rules.Display} {
		if slices.Contains(one, medium) {
			accepted = true
		} else if slices.Contains(one, other) {
			return false
		}
	}
	return accepted
}
