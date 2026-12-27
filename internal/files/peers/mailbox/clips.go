package mailbox

import (
	"context"
	"database/sql"
)

// ClipLifetime e quanto espera o que ninguem copiou: pode ser uma palavra-passe.
const ClipLifetime = "24 hours"

// WaitingClip diz se o ficheiro existe so para a area de transferencia deste celular.
func WaitingClip(ctx context.Context, db *sql.DB, pairingID, fileID string) bool {
	var clip bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM phone_files_out WHERE pairing_id = $1 AND file_id::text = $2 AND clipboard)`, pairingID, fileID).Scan(&clip)
	return err == nil && clip
}

// ExpiredClips devolve as chaves no disco do que passou do prazo, por receber
// aqui (received) ou por um celular (queued, com o id do ficheiro).
func ExpiredClips(ctx context.Context, db *sql.DB) (received, queued map[string]string, err error) {
	received, err = keysByID(ctx, db, `SELECT id::text, object_key FROM peer_files_in
		WHERE clipboard AND state = 'pending' AND created_at < CURRENT_TIMESTAMP - INTERVAL '`+ClipLifetime+`'`)
	if err != nil {
		return nil, nil, err
	}
	queued, err = keysByID(ctx, db, `SELECT f.id::text, f.object_key FROM shared_files f JOIN phone_files_out o ON o.file_id = f.id
		WHERE o.clipboard AND o.sent_at < CURRENT_TIMESTAMP - INTERVAL '`+ClipLifetime+`'`)
	return received, queued, err
}

func keysByID(ctx context.Context, db *sql.DB, query string) (map[string]string, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := map[string]string{}
	for rows.Next() {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, err
		}
		keys[id] = key
	}
	return keys, rows.Err()
}
