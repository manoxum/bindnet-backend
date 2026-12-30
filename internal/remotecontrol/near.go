package remotecontrol

// PIN: abre so a quem esta perto (rede local, USB ou Bluetooth). O acordo que ele abre
// fica «perto»: enquanto valer, nao passa pela internet. De fora entra-se com a senha.

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"time"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/remotecontrol/restore"
	"bindnet/backend/internal/remotecontrol/resume"
)

const (
	minPIN = 4
	maxPIN = 12
)

func validPIN(pin string) bool {
	return len(pin) >= minPIN && len(pin) <= maxPIN && !slices.ContainsFunc([]byte(pin), func(c byte) bool { return c < '0' || c > '9' })
}

// arrival diz como chegou um pedido (pairing.Service).
type arrival interface {
	RequestMedium(context.Context, *http.Request, pairing.Pairing) string
	Tunnelled(*http.Request) bool
}

// arrivedNear: o pedido veio da mesma casa. Na duvida, nao.
func arrivedNear(ctx context.Context, r *http.Request, p pairing.Pairing, pairings arrival) bool {
	// A rede local de um router com portas abertas mostra enderecos publicos; e um fio que
	// este no abriu para fora mostra o dele proprio, venha quem vier do outro lado.
	if !media.Local(protocol.RequestSource(r)) || pairings.Tunnelled(r) {
		return false
	}
	return slices.Contains([]string{media.Network, media.USB, media.Bluetooth}, pairings.RequestMedium(ctx, r, p))
}

// reach sao os meios por onde este acordo pode mesmo ir.
func (g Grant) reach() media.Rules {
	rules := g.Media
	if g.Near {
		rules.Control, rules.Display = nearby(rules.Control), nearby(rules.Display)
	}
	return rules
}

// nearby tira a internet. Uma lista vazia contaria como «todos» no agente.
func nearby(accepted []string) []string {
	left := slices.DeleteFunc(slices.Clone(accepted), func(name string) bool { return name == media.Gateway || name == media.P2P })
	if len(left) == 0 {
		return []string{""}
	}
	return left
}

// registerRestore liga a «reposicao da sessao»: as rotas do painel daqui e a que o outro
// computador usa para mostrar que sabe o PIN ou a senha deste (pacote restore).
func registerRestore(mux *http.ServeMux, admin *auth.Administrator, s *Service, pairings *pairing.Service, aud *audit.Client) {
	restore.RegisterRoutes(mux, admin, s.db, s.restores, aud)
	host := restoreHost{s, pairings, aud}
	restore.RegisterPeer(mux, host, s.public)
	resume.RegisterRoutes(mux, admin, s.sessions, host, aud)
}

// restoreHost responde pelo computador visitado.
type restoreHost struct {
	s        *Service
	pairings *pairing.Service
	aud      *audit.Client
}

func (h restoreHost) Signed(r *http.Request, id string, body []byte) (pairing.Pairing, error) {
	return h.pairings.SignedLive(r, id, body)
}

func (h restoreHost) Near(r *http.Request, p pairing.Pairing) bool {
	return arrivedNear(r.Context(), r, p, h.pairings)
}

func (h restoreHost) Tunnelled(r *http.Request) bool { return h.pairings.Tunnelled(r) }

func (h restoreHost) Secret(ctx context.Context, id string) (has, locked bool, err error) {
	var until sql.NullTime
	err = h.s.db.QueryRowContext(ctx, `SELECT locked_until FROM mesh_remote_password WHERE pairing_id = $1::uuid`, id).Scan(&until)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	return err == nil, until.Valid && time.Now().Before(until.Time), err
}

// Check e a verificacao de sempre, com as mesmas tentativas erradas e o mesmo bloqueio. So se
// chega aqui ao alcance; o PIN so vale quando a propria ligacao o mostra.
func (h restoreHost) Check(ctx context.Context, p pairing.Pairing, subject, proof string, pin bool) error {
	_, _, err := h.s.checkPassword(ctx, p, message{GrantID: subject, Proof: proof, near: pin})
	return err
}

func (h restoreHost) Active(ctx context.Context, id string) (bool, error) {
	for _, kind := range []*Service{h.s, h.s.display} {
		e, err := kind.find(ctx, id)
		if err != nil {
			return false, err
		}
		if newNode(e.pairing, e.grant, time.Now()).State == StateActive {
			return true, nil
		}
	}
	return false, nil
}

func (h restoreHost) Reopened(ctx context.Context, p pairing.Pairing) {
	h.aud.Record(ctx, "remote_control_restore_near", "", map[string]any{"section": "remote-control", "id": p.ID})
	h.s.peers.Notify("Sessão reposta", p.PeerName+" voltou a ficar perto e reabriu sozinho o que tinha aberto neste computador. Para o impedir, encerre a sessão em Ecrãs.", false)
}

func (h restoreHost) Restored(ctx context.Context, p pairing.Pairing) {
	h.s.sessions.Authorize(p.ID)
	h.aud.Record(ctx, "remote_control_restore_allowed", "", map[string]any{"section": "remote-control", "id": p.ID})
	h.s.peers.Notify("Sessão reposta", p.PeerName+" voltou a ligar-se e repôs o que tinha aberto, com o PIN ou a senha deste computador.", false)
}
