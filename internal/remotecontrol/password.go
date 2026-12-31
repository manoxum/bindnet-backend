package remotecontrol

// Senha de acesso: cada no pode ter a sua, e quem a der controla este computador ou projeta nele sem ninguem
// ter de aceitar. Pela rede so passa uma prova ligada ao pedido; aqui guarda-se a chave derivada, nunca a senha.

import (
	"context"
	"crypto/hmac"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/remotecontrol/proof"
	"bindnet/backend/internal/strength"
)

const (
	maxFailures = 5
	lockFor     = 15 * time.Minute
)

// errNotTrusted: a senha define-se depois de os dois lados terem aceite o emparelhamento.
var errNotTrusted = errors.New("só pode definir a senha depois de o emparelhamento ser aceite pelos dois lados")

// SetPassword define a senha com que este no passa a controlar este computador;
// screen diz se com ela tambem ve o ecra. Senha vazia retira-a.
func (s *Service) SetPassword(ctx context.Context, id, password string, screen bool) (Node, error) {
	e, err := s.find(ctx, id)
	if err != nil {
		return Node{}, err
	}
	if password == "" {
		_, err = s.db.ExecContext(ctx, `DELETE FROM mesh_remote_password WHERE pairing_id = $1::uuid`, id)
	} else {
		if !e.pairing.Live(time.Now()) {
			return Node{}, errNotTrusted
		}
		if weak := strength.Password(password); weak != nil {
			return Node{}, weak
		}
		_, err = s.db.ExecContext(ctx, `
			INSERT INTO mesh_remote_password (pairing_id, access_key, screen, failures, locked_until, updated_at)
			VALUES ($1::uuid, $2, $3, 0, NULL, CURRENT_TIMESTAMP)
			ON CONFLICT (pairing_id) DO UPDATE SET access_key = EXCLUDED.access_key, screen = EXCLUDED.screen, password_id = NULL, pin_key = '',
				failures = 0, locked_until = NULL, updated_at = CURRENT_TIMESTAMP`,
			id, hex.EncodeToString(proof.Key(password, id)), screen)
	}
	if err != nil {
		return Node{}, err
	}
	s.wake()
	node := newNode(e.pairing, e.grant, time.Now())
	node.Password, node.PasswordScreen = password != "", password != "" && screen
	return node, nil
}

type nodePassword struct {
	id          string
	screen, pin bool
	locked      *time.Time // so enquanto o bloqueio durar
}

// passwords devolve a senha de cada no que tem uma.
func passwords(ctx context.Context, db *sql.DB) (map[string]nodePassword, error) {
	rows, err := db.QueryContext(ctx, `SELECT pairing_id::text, screen, pin_key <> '', COALESCE(password_id::text, ''),
		CASE WHEN locked_until > CURRENT_TIMESTAMP THEN locked_until END FROM mesh_remote_password`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := map[string]nodePassword{}
	for rows.Next() {
		var id string
		var found nodePassword
		if err := rows.Scan(&id, &found.screen, &found.pin, &found.id, &found.locked); err != nil {
			return nil, err
		}
		all[id] = found
	}
	return all, rows.Err()
}

// checkPassword confere a prova de um pedido e devolve se inclui o ecra e se foi o PIN. De
// longe o PIN nem se experimenta: dizer que estava certo ajudava a adivinha-lo.
func (s *Service) checkPassword(ctx context.Context, p pairing.Pairing, m message) (includes, byPIN bool, err error) {
	s.guard.Lock()
	defer s.guard.Unlock()
	var stored, pin string
	var screen bool
	var failures int
	var locked sql.NullTime
	err = s.db.QueryRowContext(ctx, `SELECT access_key, pin_key, screen, failures, locked_until FROM mesh_remote_password
		WHERE pairing_id = $1::uuid`, p.ID).Scan(&stored, &pin, &screen, &failures, &locked)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, refusal{http.StatusForbidden, "este computador não definiu uma senha para este nó; peça sem senha"}
	}
	if err != nil {
		return false, false, err
	}
	if locked.Valid && time.Now().Before(locked.Time) {
		return false, false, refusal{http.StatusTooManyRequests, "demasiadas senhas erradas; tente daqui a 15 minutos"}
	}
	if m.PIN && !m.near && pin != "" {
		return false, false, errNotNear
	}
	right, err := proves(stored, p, m)
	if err == nil && !right && m.near {
		right, err = proves(pin, p, m)
		byPIN = right
	}
	if err != nil {
		return false, false, err
	}
	var until any
	if right {
		failures = 0
	} else if failures++; failures >= maxFailures {
		failures, until = 0, time.Now().Add(lockFor)
		s.peers.Notify("Senha de acesso remoto bloqueada", p.PeerName+" errou a senha "+"várias vezes.", true)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE mesh_remote_password SET failures = $2, locked_until = $3
		WHERE pairing_id = $1::uuid`, p.ID, failures, until); err != nil {
		return false, false, err
	}
	if !right {
		reportAccess(s.kind, p.ID, false, byPIN, "senha ou PIN errado")
		if pin != "" && !m.near {
			return false, false, refusal{http.StatusForbidden, "senha errada; este PC não o vê como perto, por isso o PIN não serve: use a senha"}
		}
		return false, false, refusal{http.StatusForbidden, "senha ou PIN errado"}
	}
	reportAccess(s.kind, p.ID, true, byPIN, "")
	return screen, byPIN, nil
}

// proves: a prova do pedido foi feita com este segredo; sem segredo, nunca.
func proves(stored string, p pairing.Pairing, m message) (bool, error) {
	if stored == "" {
		return false, nil
	}
	key, err := hex.DecodeString(stored)
	if err != nil {
		return false, err
	}
	expected, err := proof.Of(key, p.SharedKey, m.GrantID)
	return err == nil && hmac.Equal([]byte(expected), []byte(m.Proof)), err
}
