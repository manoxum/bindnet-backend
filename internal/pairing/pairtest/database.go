package pairtest

import (
	"database/sql"
	"database/sql/driver"
	"io"
	"strings"
	"sync"
	"time"
)

// Base falsa, por no, para emparelhar sem PostgreSQL: a identidade e os
// emparelhamentos (gravar substitui pelo id, como na verdadeira; apagar e
// atualizar ignoram-se). O DSN e "ensaio#nome do no|DISCOVER_VISIBLE".

func init() { sql.Register("pairingfake", &fakeDriver{nodes: map[string]*fakeNode{}}) }

type fakeDriver struct {
	mu    sync.Mutex
	nodes map[string]*fakeNode
}

func (d *fakeDriver) Open(dsn string) (driver.Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.nodes[dsn] == nil {
		_, node, _ := strings.Cut(dsn, "#")
		name, visible, _ := strings.Cut(node, "|")
		d.nodes[dsn] = &fakeNode{name: name, visible: visible, pairings: map[string][]driver.Value{}}
	}
	return d.nodes[dsn], nil
}

type fakeNode struct {
	mu            sync.Mutex
	name, visible string
	pairings      map[string][]driver.Value // pela ordem das colunas do SELECT
}

func (n *fakeNode) Prepare(query string) (driver.Stmt, error) { return fakeStmt{n, query}, nil }
func (n *fakeNode) Close() error                              { return nil }
func (n *fakeNode) Begin() (driver.Tx, error)                 { return nil, driver.ErrSkip }

type fakeStmt struct {
	node  *fakeNode
	query string
}

func (fakeStmt) Close() error  { return nil }
func (fakeStmt) NumInput() int { return -1 }

func (s fakeStmt) Exec(args []driver.Value) (driver.Result, error) {
	if strings.Contains(s.query, "INSERT INTO mesh_pairings") {
		// created_at e updated_at entram depois de last_error (20 colunas).
		row := append(append(append([]driver.Value{}, args[:20]...), time.Now(), time.Now()), args[20:]...)
		row = append(row, "", false, false) // local_names, peer_offer_local e local_names_off, que o INSERT nao escreve
		s.node.mu.Lock()
		defer s.node.mu.Unlock()
		s.node.pairings[args[0].(string)] = row
	}
	return driver.ResultNoRows, nil
}

func (s fakeStmt) Query(args []driver.Value) (driver.Rows, error) {
	n := s.node
	n.mu.Lock()
	defer n.mu.Unlock()
	one := func(values ...driver.Value) (driver.Rows, error) {
		return &fakeRows{len(values), [][]driver.Value{values}}, nil
	}
	switch {
	case strings.Contains(s.query, "discover_node_identity"):
		return one(strings.Repeat(n.name[len(n.name)-1:], 32))
	case strings.Contains(s.query, "FROM dns_config"):
		return &fakeRows{2, [][]driver.Value{{"DISCOVER_NODE_NAME", n.name}, {"DISCOVER_VISIBLE", n.visible}}}, nil
	case strings.Contains(s.query, "SELECT count(*) FROM mesh_pairings"):
		return one(int64(0))
	case strings.Contains(s.query, "FROM mesh_pairings WHERE id"):
		if row, found := n.pairings[args[0].(string)]; found {
			return one(row...)
		}
		return &fakeRows{columns: 34}, nil
	case strings.Contains(s.query, "FROM mesh_pairings ORDER BY"):
		rows := &fakeRows{columns: 34}
		for _, row := range n.pairings {
			rows.rows = append(rows.rows, row)
		}
		return rows, nil
	}
	return &fakeRows{columns: 1}, nil
}

type fakeRows struct {
	columns int
	rows    [][]driver.Value
}

func (r *fakeRows) Columns() []string { return make([]string, r.columns) }
func (r *fakeRows) Close() error      { return nil }

func (r *fakeRows) Next(dest []driver.Value) error {
	if len(r.rows) == 0 {
		return io.EOF
	}
	copy(dest, r.rows[0])
	r.rows = r.rows[1:]
	return nil
}
