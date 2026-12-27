// Package dbtx descreve o que ha de comum entre a base e uma transacao, para
// a mesma escrita servir sozinha ou dentro de uma operacao maior.
package dbtx

import "database/sql"

// Querier e cumprido por *sql.DB e *sql.Tx.
type Querier interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}
