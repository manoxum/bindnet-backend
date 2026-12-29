package trace

import (
	"context"
	"fmt"
)

const verifyBatch = 1000

// Check diz se a cadeia esta inteira. BrokenAt e a primeira linha que nao bate.
type Check struct {
	OK       bool  `json:"ok"`
	Rows     int   `json:"rows"`
	BrokenAt int64 `json:"brokenAt,omitempty"`
}

// Verify percorre a cadeia. A primeira linha que resta e a ancora: o que a
// retencao apagou antes dela ja nao se confere.
func (l *Ledger) Verify(ctx context.Context) (Check, error) {
	check, last, previous := Check{OK: true}, int64(0), ""
	query := fmt.Sprintf(`SELECT %s FROM mesh_trace WHERE seq > $1 ORDER BY seq LIMIT %d`, columns, verifyBatch)
	for {
		found, err := l.read(ctx, query, last)
		if err != nil || len(found) == 0 {
			return check, err
		}
		for _, e := range found {
			if check.Rows > 0 && e.PrevHash != previous || sum(e) != e.Hash {
				return Check{Rows: check.Rows, BrokenAt: e.Seq}, nil
			}
			check.Rows, previous, last = check.Rows+1, e.Hash, e.Seq
		}
	}
}
