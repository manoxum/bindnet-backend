package trace

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
)

// chainLock poe em fila quem acrescenta: cada linha precisa do hash da anterior.
const chainLock = 0x62696e6474726163

// sum e o hash da linha: tudo menos o numero de ordem e o proprio hash. Os
// detalhes passam por JSON antes, para darem o mesmo depois de lidos da base.
func sum(e Event) string {
	e.Seq, e.Hash = 0, ""
	e.At, e.RecordedAt = e.At.UTC(), e.RecordedAt.UTC()
	raw, _ := json.Marshal(e.Details)
	e.Details = map[string]any{}
	_ = json.Unmarshal(raw, &e.Details)
	raw, _ = json.Marshal(e)
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

// Record acrescenta um acontecimento. O mesmo ID segunda vez nao faz nada.
// Quem chama nunca o faz no caminho dos gestos ou da imagem.
func (l *Ledger) Record(ctx context.Context, event Event) error {
	e, err := clean(event, time.Now())
	if err != nil {
		return err
	}
	tx, err := l.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(chainLock)); err != nil {
		return err
	}
	var found bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mesh_trace WHERE id = $1)`, e.ID).Scan(&found); err != nil || found {
		return err
	}
	err = tx.QueryRowContext(ctx, `SELECT hash FROM mesh_trace ORDER BY seq DESC LIMIT 1`).Scan(&e.PrevHash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	details, err := json.Marshal(e.Details)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO mesh_trace (id, at, recorded_at, source, channel, action, direction, pairing_id,
		actor, object, items, size_bytes, moved_bytes, result, reason, ip, mac, device_name, os, app_version, medium, details, backup_ref, prev_hash, hash)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, '')::uuid, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25)`,
		e.ID, e.At, e.RecordedAt, e.Source, e.Channel, e.Action, e.Direction, e.PairingID, e.Actor, e.Object, e.Items, e.Size, e.Moved,
		e.Result, e.Reason, e.IP, e.MAC, e.DeviceName, e.OS, e.AppVersion, e.Medium, string(details), e.BackupRef, e.PrevHash, sum(e))
	if err != nil {
		return err
	}
	return tx.Commit()
}
