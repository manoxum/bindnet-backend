package trace

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	defaultLimit = 50
	maxLimit     = 200
)

// Filter escolhe o que ler; o vazio nao filtra. Before e o Seq da ultima linha
// ja vista (paginacao, das mais recentes para as mais antigas).
type Filter struct {
	PairingID, Direction, Channel string
	From, To                      time.Time
	Before                        int64
	Limit                         int
}

const columns = `seq, id, at, recorded_at, source, channel, action, direction, COALESCE(pairing_id::text, ''), actor, object,
	items, size_bytes, moved_bytes, result, reason, ip, mac, device_name, os, app_version, medium, details, backup_ref, prev_hash, hash`

// where monta as condicoes; os valores vao sempre como parametros.
func (f Filter) where() (string, []any) {
	parts, args := []string{"true"}, []any{}
	add := func(condition string, value any) {
		args = append(args, value)
		parts = append(parts, fmt.Sprintf(condition, len(args)))
	}
	if f.PairingID != "" {
		add("pairing_id::text = $%d", f.PairingID)
	}
	if f.Direction != "" {
		add("direction = $%d", f.Direction)
	}
	if f.Channel != "" {
		add("channel = $%d", f.Channel)
	}
	if !f.From.IsZero() {
		add("at >= $%d", f.From)
	}
	if !f.To.IsZero() {
		add("at < $%d", f.To)
	}
	if f.Before > 0 {
		add("seq < $%d", f.Before)
	}
	return strings.Join(parts, " AND "), args
}

// List devolve ate Limit linhas, por ordem de registo, da mais recente para tras.
func (l *Ledger) List(ctx context.Context, f Filter) ([]Event, error) {
	if f.Limit < 1 {
		f.Limit = defaultLimit
	}
	condition, args := f.where()
	args = append(args, min(f.Limit, maxLimit))
	return l.read(ctx, fmt.Sprintf(`SELECT %s FROM mesh_trace WHERE %s ORDER BY seq DESC LIMIT $%d`, columns, condition, len(args)), args...)
}

func (l *Ledger) read(ctx context.Context, query string, args ...any) ([]Event, error) {
	rows, err := l.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []Event{}
	for rows.Next() {
		var e Event
		var details []byte
		if err := rows.Scan(&e.Seq, &e.ID, &e.At, &e.RecordedAt, &e.Source, &e.Channel, &e.Action, &e.Direction, &e.PairingID, &e.Actor,
			&e.Object, &e.Items, &e.Size, &e.Moved, &e.Result, &e.Reason, &e.IP, &e.MAC, &e.DeviceName, &e.OS, &e.AppVersion, &e.Medium,
			&details, &e.BackupRef, &e.PrevHash, &e.Hash); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(details, &e.Details); err != nil {
			return nil, err
		}
		found = append(found, e)
	}
	return found, rows.Err()
}
