package users

import (
	"context"
	"database/sql"
	"time"
)

// old e uma senha da tabela de antes, que so deixava haver uma por no.
type old struct {
	node, user, key, pin string
	screen, again        bool
	failures             int
	locked               *time.Time
}

// adopt passa para os utilizadores as senhas da tabela de antes, sem perder nenhuma: a de um so no ganha um utilizador
// com o nome desse no. Corre na primeira leitura, e outra vez depois de repor uma copia antiga. As linhas antigas
// ficam ate o utilizador ser alterado: quem volte a versao anterior continua a entrar.
func (s *Store) adopt(ctx context.Context) error {
	const waiting = `adopted_at IS NULL OR adopted_at < updated_at`
	var found bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mesh_remote_password WHERE `+waiting+`)`).Scan(&found); err != nil || !found {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `SELECT pairing_id::text, COALESCE(password_id::text, ''), access_key, pin_key, screen, adopted_at IS NOT NULL, failures,
		locked_until FROM mesh_remote_password WHERE `+waiting+` ORDER BY pairing_id FOR UPDATE`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var all []old
	for rows.Next() {
		var o old
		if err := rows.Scan(&o.node, &o.user, &o.key, &o.pin, &o.screen, &o.again, &o.failures, &o.locked); err != nil {
			return err
		}
		all = append(all, o)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, o := range all {
		if err := o.move(ctx, tx); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (o old) move(ctx context.Context, tx *sql.Tx) error {
	if o.again {
		// A versao anterior trocou a senha deste no: a que havia antes nao pode voltar a servir.
		if _, err := tx.ExecContext(ctx, `DELETE FROM mesh_remote_user_node n USING mesh_access_password a
			WHERE n.user_id = a.id AND NOT a.any_node AND n.pairing_id = $1::uuid`, o.node); err != nil {
			return err
		}
	}
	if o.user == "" {
		if err := tx.QueryRowContext(ctx, `INSERT INTO mesh_access_password (name, screen)
			SELECT COALESCE(NULLIF(left(peer_name, 60), ''), 'Nó emparelhado'), $2 FROM mesh_pairings WHERE id = $1::uuid RETURNING id::text`, o.node, o.screen).Scan(&o.user); err != nil {
			return err
		}
	}
	if err := link(ctx, tx, o.user, o.node, o.key, o.pin); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO mesh_remote_attempts (pairing_id, failures, locked_until) VALUES ($1::uuid, $2, $3)
		ON CONFLICT (pairing_id) DO NOTHING`, o.node, o.failures, o.locked); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE mesh_remote_password SET password_id = $2::uuid, adopted_at = CURRENT_TIMESTAMP WHERE pairing_id = $1::uuid`, o.node, o.user)
	return err
}

// execer e uma base ou uma transacao.
type execer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// link deixa um utilizador entrar de um no, com as chaves derivadas para ele.
func link(ctx context.Context, db execer, user, node, key, pin string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO mesh_remote_user_node (user_id, pairing_id, access_key, pin_key) VALUES ($1::uuid, $2::uuid, $3, $4)
		ON CONFLICT (user_id, pairing_id) DO UPDATE SET access_key = EXCLUDED.access_key, pin_key = EXCLUDED.pin_key`, user, node, key, pin)
	return err
}
