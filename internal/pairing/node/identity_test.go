package node

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

// Base falsa: so o que Identity le. O valor da ligacao e o de DISCOVER_VISIBLE
// (vazio: a chave nao existe).

func init() { sql.Register("identityfake", identityDriver{}) }

type identityDriver struct{}

func (identityDriver) Open(visible string) (driver.Conn, error) { return identityConn{visible}, nil }

type identityConn struct{ visible string }

func (c identityConn) Prepare(query string) (driver.Stmt, error) { return identityStmt{c, query}, nil }
func (identityConn) Close() error                                { return nil }
func (identityConn) Begin() (driver.Tx, error)                   { return nil, driver.ErrSkip }

type identityStmt struct {
	conn  identityConn
	query string
}

func (identityStmt) Close() error                               { return nil }
func (identityStmt) NumInput() int                              { return -1 }
func (identityStmt) Exec([]driver.Value) (driver.Result, error) { return driver.ResultNoRows, nil }

func (s identityStmt) Query([]driver.Value) (driver.Rows, error) {
	switch {
	case strings.Contains(s.query, "discover_node_identity"):
		return &identityRows{columns: 1, rows: [][]driver.Value{{"fp-own"}}}, nil
	case strings.Contains(s.query, "FROM dns_config"):
		rows := [][]driver.Value{{"DISCOVER_NODE_NAME", "no-de-teste"}}
		if s.conn.visible != "" {
			rows = append(rows, []driver.Value{"DISCOVER_VISIBLE", s.conn.visible})
		}
		return &identityRows{columns: 2, rows: rows}, nil
	}
	return &identityRows{columns: 1}, nil
}

type identityRows struct {
	columns int
	rows    [][]driver.Value
}

func (r *identityRows) Columns() []string { return make([]string, r.columns) }
func (r *identityRows) Close() error      { return nil }

func (r *identityRows) Next(dest []driver.Value) error {
	if len(r.rows) == 0 {
		return io.EOF
	}
	copy(dest, r.rows[0])
	r.rows = r.rows[1:]
	return nil
}

func TestPublicIdentityHidesTheNameWithLocationOff(t *testing.T) {
	for _, c := range []struct{ visible, body string }{
		{"", `{"fingerprint":"fp-own","nodeName":"no-de-teste"}`},
		{"true", `{"fingerprint":"fp-own","nodeName":"no-de-teste"}`},
		{"false", `{"fingerprint":"fp-own"}`},
	} {
		db, err := sql.Open("identityfake", c.visible)
		if err != nil {
			t.Fatal(err)
		}
		identity, ok := (&Node{DB: db}).PublicIdentity(context.Background())
		body, _ := json.Marshal(identity)
		if !ok || string(body) != c.body {
			t.Errorf("DISCOVER_VISIBLE=%q: ok=%v %s, esperava %s", c.visible, ok, body, c.body)
		}
		db.Close()
	}
}
