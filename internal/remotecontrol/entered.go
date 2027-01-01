package remotecontrol

// O que um utilizador remoto abre fica preso ao acordo dele: suspende-lo, apaga-lo ou tirar-lhe acesso encerra logo o
// que tiver aberto. As sessoes que o dono aceitou a mao nao sao de nenhum utilizador e ficam como estao.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"bindnet/backend/internal/remotecontrol/users"
	"bindnet/backend/internal/remotecontrol/users/agreement"
)

// given sao os termos pedidos com o que este acordo da; um erro se nao der nada do que se pediu. Mostrar o ecra
// daqui no outro no e ve-lo; receber o dele e usar este como monitor.
func (k Kind) given(terms Terms, r agreement.Rights) (Terms, error) {
	if k == Display {
		if terms.Mode != ModeReceive && !r.Screen {
			return terms, refusal{http.StatusForbidden, "este utilizador não pode ver o ecrã deste computador; peça sem senha"}
		}
		if terms.Mode != ModeSend && !r.Display {
			return terms, refusal{http.StatusForbidden, "este utilizador não pode usar este computador como ecrã externo; peça sem senha"}
		}
		return terms, nil
	}
	terms.Screen = terms.Screen && r.Screen
	if !r.Pointer && !terms.Screen {
		return terms, refusal{http.StatusForbidden, "este utilizador não pode controlar este computador; peça sem senha"}
	}
	return terms, nil
}

// fits diz se uma sessao aberta cabe neste acordo.
func (k Kind) fits(g Grant, r agreement.Rights) bool {
	now, err := k.given(g.Terms, r)
	return err == nil && now == g.Terms && (k == Display || r.Pointer || g.ViewOnly)
}

func (s *Service) stillAllowed(ctx context.Context, user, node string, terms Terms) bool {
	rights, can, err := s.users.Still(ctx, user, node)
	now, refused := s.kind.given(terms, rights)
	return err == nil && can && refused == nil && now == terms
}

// openedBy regista quem entrou e, se o acordo so deixa ver, tira o rato e o teclado. O que o dono escolheu a mao fica.
func (s *Service) openedBy(ctx context.Context, u users.User, node string, g *Grant) error {
	forced, err := s.users.Forced(ctx, node, s.kind.peer)
	if err != nil {
		return err
	}
	if forced {
		g.ViewOnly = false
	}
	forced = s.kind == Control && !u.Rights.Pointer && !g.ViewOnly
	g.ViewOnly = g.ViewOnly || forced
	return s.users.Opened(ctx, users.Entry{Node: node, Kind: s.kind.peer, Grant: g.ID, User: u.ID, ViewForced: forced})
}

// covers: quem destranca ou repoe uma sessao nao pode ganhar mais do que o seu acordo da.
func (s *Service) covers(ctx context.Context, r agreement.Rights, node string) error {
	for _, kind := range []*Service{s, s.display} {
		e, err := kind.find(ctx, node)
		if err != nil {
			return err
		}
		if newNode(e.pairing, e.grant, time.Now()).State == StateActive && e.grant.Mode != ModeSend && !kind.kind.fits(e.grant, r) {
			return refusal{http.StatusForbidden, "esta sessão dá mais do que o acordo deste utilizador; encerre-a e volte a entrar"}
		}
	}
	return nil
}

// changing altera os utilizadores sem nenhum pedido com senha a meio e, no fim, encerra o que deixou de ser permitido.
func (s *Service) changing(ctx context.Context, change func() error) error {
	s.saving.Lock()
	s.display.saving.Lock()
	err := change()
	s.display.saving.Unlock()
	s.saving.Unlock()
	if err != nil {
		return err
	}
	// Fechar a pagina a meio nao pode deixar uma sessao por encerrar.
	err = s.enforce(context.WithoutCancel(ctx))
	s.wake()
	return err
}

func (s *Service) enforce(ctx context.Context) error {
	entries, failure := s.users.Entries(ctx)
	for _, entry := range entries {
		kind := s
		if entry.Kind == s.display.kind.peer {
			kind = s.display
		}
		e, err := kind.find(ctx, entry.Node)
		if err != nil || e.grant.ID != entry.Grant || e.grant.State != StateActive {
			continue
		}
		rights, can, err := s.users.Still(ctx, entry.User, entry.Node)
		if err == nil && can && kind.kind.fits(e.grant, rights) {
			continue
		}
		_, err = kind.End(ctx, entry.Node)
		failure = errors.Join(failure, err)
	}
	return failure
}

// live sao os nos emparelhados e se o emparelhamento ja vale.
func (s *Service) live(ctx context.Context) (map[string]bool, error) {
	known, err := s.peers.List(ctx)
	all := map[string]bool{}
	for _, one := range known {
		all[one.ID] = one.Pairing.Live(time.Now())
	}
	return all, err
}

// SaveUser cria ou altera um utilizador remoto.
func (s *Service) SaveUser(ctx context.Context, id string, in users.Input) (saved users.User, err error) {
	live, err := s.live(ctx)
	if err != nil {
		return saved, err
	}
	err = s.changing(ctx, func() error { saved, err = s.users.Save(ctx, id, in, live); return err })
	return saved, err
}

// DeleteUser apaga um utilizador remoto.
func (s *Service) DeleteUser(ctx context.Context, id string) error {
	return s.changing(ctx, func() error { return s.users.Delete(ctx, id) })
}

// SaveStandard muda o acordo padrao.
func (s *Service) SaveStandard(ctx context.Context, changes agreement.Choices) error {
	return s.changing(ctx, func() error { return agreement.SaveStandard(ctx, s.db, changes) })
}

func (s *Service) standard(ctx context.Context) (agreement.Choices, error) {
	return agreement.Standard(ctx, s.db)
}
