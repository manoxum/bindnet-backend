package push

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"bindnet/backend/internal/notify/push/webpush"
)

const (
	// maxPerUser: dispositivos com avisos ligados por utilizador.
	maxPerUser = 10
	// idleDays: igual ao prazo de uma sessao do painel que ninguem usa.
	idleDays = 400
)

var (
	errLimit   = errors.New("já há 10 dispositivos com avisos; retire um da lista antes de ligar este")
	errUnknown = errors.New("este dispositivo não tem avisos ligados")
)

// row e uma inscricao guardada: um browser, ligado a uma sessao do painel.
type row struct {
	id         int64
	sessionRef string
	label      string
	kinds      []string
	sub        webpush.Subscription
	createdAt  time.Time
	lastOK     sql.NullTime
	lastError  string
}

const columns = `id, session_ref, label, kinds, endpoint, p256dh, auth, created_at, last_ok_at, last_error`

func scan(from interface{ Scan(...any) error }) (row, error) {
	var r row
	var kinds string
	err := from.Scan(&r.id, &r.sessionRef, &r.label, &kinds, &r.sub.Endpoint, &r.sub.P256dh, &r.sub.Auth, &r.createdAt, &r.lastOK, &r.lastError)
	r.kinds = strings.FieldsFunc(kinds, func(c rune) bool { return c == ',' })
	return r, err
}

// loadKey le a chave VAPID, criando-a na primeira vez.
func loadKey(ctx context.Context, db *sql.DB) (webpush.Key, error) {
	_, secret, err := webpush.NewKey()
	if err != nil {
		return webpush.Key{}, err
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO push_config (id, vapid_private_key) VALUES (1, $1) ON CONFLICT (id) DO NOTHING`, secret); err != nil {
		return webpush.Key{}, err
	}
	if err := db.QueryRowContext(ctx, `SELECT vapid_private_key FROM push_config WHERE id = 1`).Scan(&secret); err != nil {
		return webpush.Key{}, err
	}
	return webpush.LoadKey(secret)
}

func list(ctx context.Context, db *sql.DB) ([]row, error) {
	rows, err := db.QueryContext(ctx, `SELECT `+columns+` FROM push_subscriptions ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []row
	for rows.Next() {
		r, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func find(ctx context.Context, db *sql.DB, id int64) (row, error) {
	return scan(db.QueryRowContext(ctx, `SELECT `+columns+` FROM push_subscriptions WHERE id = $1`, id))
}

// save guarda a inscricao da sessao, que so tem uma: a nova substitui a
// anterior. Sem kinds (o browser renovou o endereco) mantem as que havia, e
// recusa se entretanto a inscricao foi retirada.
func save(ctx context.Context, db *sql.DB, username string, r row) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Pedidos simultaneos nao passam do limite.
	if _, err := tx.ExecContext(ctx, `LOCK TABLE push_subscriptions IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return err
	}
	kinds := strings.Join(r.kinds, ",")
	if r.kinds == nil {
		err := tx.QueryRowContext(ctx, `SELECT kinds FROM push_subscriptions WHERE session_ref = $1`, r.sessionRef).Scan(&kinds)
		if errors.Is(err, sql.ErrNoRows) {
			return errUnknown
		}
		if err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE session_ref = $1 OR endpoint = $2`, r.sessionRef, r.sub.Endpoint); err != nil {
		return err
	}
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM push_subscriptions WHERE username = $1`, username).Scan(&count); err != nil {
		return err
	}
	if count >= maxPerUser {
		return errLimit
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO push_subscriptions (username, session_ref, label, kinds, endpoint, p256dh, auth) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		username, r.sessionRef, r.label, kinds, r.sub.Endpoint, r.sub.P256dh, r.sub.Auth); err != nil {
		return err
	}
	return tx.Commit()
}
