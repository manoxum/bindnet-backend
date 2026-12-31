// Package store abre a base embutida do backend (SQLite sem cgo) e aplica o seu
// esquema. So o backend abre o ficheiro.
//
// O SQL das areas convertidas corre nos dois motores: now() em vez de
// CURRENT_TIMESTAMP e CAST(x AS tipo) em vez de x::tipo.
package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"modernc.org/sqlite"
)

// timeLayout e a forma como o motor grava as datas: sempre em UTC, para a
// ordem do texto ser a ordem do tempo.
const timeLayout = "2006-01-02 15:04:05.000000+00:00"

func init() {
	// O CURRENT_TIMESTAMP do SQLite so tem segundos; o now() do PostgreSQL tem
	// microssegundos, e ha listas ordenadas por essa data.
	sqlite.MustRegisterFunction("now", &sqlite.FunctionImpl{
		Scalar: func(*sqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			return time.Now().UTC().Format(timeLayout), nil
		},
	})
}

// options: WAL com FULL confirma cada gravacao no disco, como o PostgreSQL; a
// cache pequena e o registo curto poupam memoria. _timezone=UTC converte as
// datas ao gravar.
var options = url.Values{
	"_pragma": {
		"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(FULL)", "foreign_keys(ON)",
		"cache_size(-256)", "wal_autocheckpoint(128)", "journal_size_limit(524288)", "trusted_schema(OFF)",
	},
	"_txlock":      {"immediate"},
	"_time_format": {"sqlite"},
	"_timezone":    {"UTC"},
}

// Open abre (ou cria) a base, confirma que esta inteira e aplica o esquema.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	// Criado antes do motor, que o faria legivel por todos: vai guardar segredos.
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	_ = file.Close()
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, err
	}
	location := url.URL{Scheme: "file", Opaque: (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath(), RawQuery: options.Encode()}
	db, err := sql.Open("sqlite", location.String())
	if err != nil {
		return nil, err
	}
	// Mais do que uma ligacao: ha codigo que consulta enquanto percorre linhas.
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(1)
	if err := prepare(ctx, db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("base embutida %s: %w", path, err)
	}
	return db, nil
}

func prepare(ctx context.Context, db *sql.DB) error {
	var state string
	if err := db.QueryRowContext(ctx, `PRAGMA quick_check(1)`).Scan(&state); err != nil {
		return err
	}
	if state != "ok" {
		return fmt.Errorf("ficheiro danificado: %s", state)
	}
	return migrate(ctx, db)
}
