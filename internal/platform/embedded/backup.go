package embedded

import (
	"context"
	"database/sql"
	"io"

	"bindnet/backend/internal/platform/embedded/rows"
)

// View e a base embutida parada num instante, para uma copia de seguranca: as
// escritas continuam e nao aparecem nela.
type View struct {
	areas *Areas
	tx    *sql.Tx
}

// Read fixa o instante. Sem areas embutidas devolve uma vista vazia.
func (a *Areas) Read(ctx context.Context) (*View, error) {
	if !a.Active() {
		return &View{}, nil
	}
	tx, err := a.embedded.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	var ignored int
	// O instante so fica fixo na primeira leitura.
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM embedded_areas`).Scan(&ignored); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	return &View{areas: a, tx: tx}, nil
}

// Holds diz se a tabela se le daqui.
func (v *View) Holds(table string) bool { return v.areas.Holds(table) }

// Close liberta o instante.
func (v *View) Close() {
	if v.tx != nil {
		_ = v.tx.Rollback()
	}
}

// WriteTable escreve em JSON as linhas da tabela que passam o filtro (vazio =
// todas; ver rows.WriteJSON).
func (v *View) WriteTable(ctx context.Context, table, where string, w io.Writer) error {
	return rows.WriteJSON(ctx, v.tx, table, where, w)
}

// Restore repoe as tabelas da base embutida a partir de uma copia. Nada muda
// ate Commit; quem chama fecha primeiro a transacao do PostgreSQL.
type Restore struct {
	areas *Areas
	tx    *sql.Tx
}

// BeginRestore abre a transacao e esvazia as tabelas (as que a copia nao trouxer
// ficam vazias, como no PostgreSQL).
func (a *Areas) BeginRestore(ctx context.Context) (*Restore, error) {
	if !a.Active() {
		return &Restore{}, nil
	}
	tx, err := a.embedded.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	for i := len(a.tables) - 1; i >= 0; i-- {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+a.tables[i]); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
	}
	return &Restore{areas: a, tx: tx}, nil
}

func (r *Restore) Holds(table string) bool { return r.areas.Holds(table) }

func (r *Restore) Rollback() {
	if r.tx != nil {
		_ = r.tx.Rollback()
	}
}

func (r *Restore) Commit() error {
	if r.tx == nil {
		return nil
	}
	return r.tx.Commit()
}

// Table repoe uma tabela a partir da lista JSON de linhas (ver rows.ReadJSON).
func (r *Restore) Table(ctx context.Context, table string, source io.Reader) error {
	return rows.ReadJSON(ctx, r.tx, table, source)
}
