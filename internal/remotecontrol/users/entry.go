package users

import (
	"context"
	"database/sql"
	"errors"

	"bindnet/backend/internal/remotecontrol/users/agreement"
)

// Entry diz que utilizador abriu a sessao de um no.
type Entry struct {
	Node, Kind, Grant string
	User              string // "" = entretanto apagado
	// ViewForced: foi o acordo do utilizador que tirou o rato e o teclado, e nao o dono a mao.
	ViewForced bool
}

// Opened regista quem abriu a sessao; so ha uma por no e tipo.
func (s *Store) Opened(ctx context.Context, e Entry) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO mesh_remote_user_entry (pairing_id, kind, grant_id, user_id, view_forced) VALUES ($1::uuid, $2, $3, $4::uuid, $5)
		ON CONFLICT (pairing_id, kind) DO UPDATE SET grant_id = EXCLUDED.grant_id, user_id = EXCLUDED.user_id, view_forced = EXCLUDED.view_forced`,
		e.Node, e.Kind, e.Grant, e.User, e.ViewForced)
	return err
}

// Entries sao as ultimas entradas de cada no, tambem as que ja acabaram: quem as le compara o acordo.
func (s *Store) Entries(ctx context.Context) ([]Entry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT pairing_id::text, kind, grant_id, COALESCE(user_id::text, ''), view_forced FROM mesh_remote_user_entry`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []Entry
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.Node, &e.Kind, &e.Grant, &e.User, &e.ViewForced); err != nil {
			return nil, err
		}
		all = append(all, e)
	}
	return all, rows.Err()
}

// Forced diz se a sessao anterior deste no so via por causa do acordo de quem entrou.
func (s *Store) Forced(ctx context.Context, node, kind string) (bool, error) {
	var forced bool
	err := s.db.QueryRowContext(ctx, `SELECT view_forced FROM mesh_remote_user_entry WHERE pairing_id = $1::uuid AND kind = $2`, node, kind).Scan(&forced)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return forced, err
}

// Still diz se um utilizador continua a poder entrar deste no, e com que acordo.
func (s *Store) Still(ctx context.Context, id, node string) (agreement.Rights, bool, error) {
	u, found, err := s.Find(ctx, id)
	return u.Rights, err == nil && found && u.Enters(node), err
}
