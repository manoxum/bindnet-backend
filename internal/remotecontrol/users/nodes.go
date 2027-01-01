package users

import (
	"context"
	"database/sql"
	"errors"
)

type pair struct{ key, pin string }

// relink refaz de onde o utilizador entra, com as chaves de cada no. A conta e cara de proposito: so se faz para os nos
// novos ou quando o segredo mudou.
func relink(ctx context.Context, tx *sql.Tx, before, after User, in Input, live map[string]bool) error {
	had, err := linked(ctx, tx, after.ID)
	if err != nil {
		return err
	}
	nodes := in.Nodes
	if after.AnyNode {
		for node := range live {
			nodes = append(nodes, node)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM mesh_remote_user_node WHERE user_id = $1::uuid`, after.ID); err != nil {
		return err
	}
	// Uma senha de antes, de um so no, guardou so a chave desse no: nao ha como a levar para outros.
	onlyKey, onlyPIN := before.HasPassword && before.secret == "" && in.Password == "" && !in.DropPassword, before.HasPIN && before.pin == "" && in.PIN == "" && !in.DropPIN
	for _, node := range nodes {
		now, known := had[node]
		if !known && (onlyKey || onlyPIN) {
			return errors.New("para entrar de outros nós, escreva outra vez o PIN ou a senha deste utilizador")
		}
		if !known || in.Password != "" || in.DropPassword {
			now.key = Derived(after.secret, node)
		}
		if !known || in.PIN != "" || in.DropPIN {
			now.pin = Derived(after.pin, node)
		}
		if err := link(ctx, tx, after.ID, node, now.key, now.pin); err != nil {
			return err
		}
	}
	return distinct(ctx, tx, after)
}

func linked(ctx context.Context, tx *sql.Tx, user string) (map[string]pair, error) {
	rows, err := tx.QueryContext(ctx, `SELECT pairing_id::text, access_key, pin_key FROM mesh_remote_user_node WHERE user_id = $1::uuid`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := map[string]pair{}
	for rows.Next() {
		var node string
		var one pair
		if err := rows.Scan(&node, &one.key, &one.pin); err != nil {
			return nil, err
		}
		all[node] = one
	}
	return all, rows.Err()
}

// distinct: e o segredo que diz quem entrou, por isso dois utilizadores do mesmo no nao podem ter o mesmo.
func distinct(ctx context.Context, tx *sql.Tx, u User) error {
	var same bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mesh_remote_user_node a JOIN mesh_remote_user_node b
			ON b.pairing_id = a.pairing_id AND b.user_id <> a.user_id
			AND (a.access_key <> '' AND b.access_key = a.access_key OR a.pin_key <> '' AND b.pin_key = a.pin_key) WHERE a.user_id = $1::uuid)
		OR EXISTS (SELECT 1 FROM mesh_access_password a JOIN mesh_access_password b ON b.id <> a.id AND (a.any_node OR b.any_node)
			AND (a.secret <> '' AND b.secret = a.secret OR a.pin <> '' AND b.pin = a.pin) WHERE a.id = $1::uuid)`, u.ID).Scan(&same)
	if err == nil && same {
		return errSameSecret
	}
	return err
}
