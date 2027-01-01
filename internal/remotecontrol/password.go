package remotecontrol

// Quem da o PIN ou a senha de um utilizador remoto controla este computador ou projeta nele sem ninguem ter de
// aceitar. Pela rede so passa uma prova ligada ao pedido; os utilizadores e as chaves estao no pacote users.

import (
	"context"
	"crypto/hmac"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/remotecontrol/proof"
	"bindnet/backend/internal/remotecontrol/users"
)

// nodePassword e o que os utilizadores de um no dao, tudo junto, para quem ainda ve uma senha por no.
type nodePassword struct {
	id          string
	screen, pin bool
	locked      *time.Time // so enquanto o bloqueio durar
}

// passwords devolve os nos de onde alguem pode entrar.
func (s *Service) passwords(ctx context.Context) (map[string]nodePassword, error) {
	everyone, err := s.users.List(ctx)
	if err != nil {
		return nil, err
	}
	locks, err := s.users.Locks(ctx)
	if err != nil {
		return nil, err
	}
	known, err := s.peers.List(ctx)
	if err != nil {
		return nil, err
	}
	all := map[string]nodePassword{}
	for _, one := range known {
		for _, u := range everyone {
			if !u.Enters(one.ID) {
				continue
			}
			now, found := all[one.ID]
			if !found {
				now.id = u.ID
				if until, locked := locks[one.ID]; locked {
					now.locked = &until
				}
			}
			now.screen, now.pin = now.screen || u.Rights.Screen, now.pin || u.HasPIN
			all[one.ID] = now
		}
	}
	return all, nil
}

// checkPassword descobre que utilizador fez a prova de um pedido e se foi com o PIN. De
// longe o PIN nem se experimenta: dizer que estava certo ajudava a adivinha-lo.
func (s *Service) checkPassword(ctx context.Context, p pairing.Pairing, m message) (who users.User, byPIN bool, err error) {
	s.guard.Lock()
	defer s.guard.Unlock()
	who, byPIN, err = s.users.Match(ctx, users.Asked{Node: p.ID, NodeName: p.PeerName, Near: m.near, PIN: m.PIN,
		Proves: func(key string) (bool, error) { return proves(key, p, m) }})
	var wrong users.Wrong
	switch {
	case err == nil:
		reportAccess(s.kind, p.ID, true, byPIN, "")
		return who, byPIN, nil
	case errors.Is(err, users.ErrNobody):
		return who, false, refusal{http.StatusForbidden, "este computador não definiu uma senha para este nó; peça sem senha"}
	case errors.Is(err, users.ErrLocked):
		return who, false, refusal{http.StatusTooManyRequests, "demasiadas senhas erradas; tente daqui a 15 minutos"}
	case errors.Is(err, users.ErrFar):
		return who, false, errNotNear
	case !errors.As(err, &wrong):
		return who, false, err
	}
	if wrong.Blocked {
		s.peers.Notify("Senha de acesso remoto bloqueada", p.PeerName+" errou a senha "+"várias vezes.", true)
	}
	reportAccess(s.kind, p.ID, false, false, "senha ou PIN errado")
	if wrong.PIN && !m.near {
		return who, false, refusal{http.StatusForbidden, "senha errada; este PC não o vê como perto, por isso o PIN não serve: use a senha"}
	}
	return who, false, refusal{http.StatusForbidden, "senha ou PIN errado"}
}

// proves: a prova do pedido foi feita com esta chave derivada.
func proves(stored string, p pairing.Pairing, m message) (bool, error) {
	key, err := hex.DecodeString(stored)
	if err != nil {
		return false, err
	}
	expected, err := proof.Of(key, p.SharedKey, m.GrantID)
	return err == nil && hmac.Equal([]byte(expected), []byte(m.Proof)), err
}
