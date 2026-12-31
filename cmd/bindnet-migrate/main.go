// bindnet-migrate recupera os dados de um PostgreSQL do Bindnet para uma base
// SQLite nova, noutro computador ou noutro ambiente. Ver docs/SoT/data.md.
//
// A ligacao (URL ou "chave=valor") vem de BINDNET_MIGRATE_DSN ou de um ficheiro:
// nunca da linha de comando, que os outros utilizadores veem.
package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/platform/embedded/recovery"
)

func main() {
	log.SetFlags(0)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		log.Fatalf("bindnet-migrate: %v", err)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("bindnet-migrate", flag.ContinueOnError)
	var options recovery.Options
	flags.StringVar(&options.Dir, "out", "", "pasta onde criar "+recovery.FileName)
	flags.BoolVar(&options.Overwrite, "overwrite", false, "substituir um "+recovery.FileName+" que ja exista")
	flags.BoolVar(&options.DryRun, "dry-run", false, "importar e conferir sem deixar nada escrito")
	dsnFile := flags.String("dsn-file", "", "ficheiro com a ligacao ao PostgreSQL (senao, BINDNET_MIGRATE_DSN)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return errors.New("argumento a mais; a ligacao nao se passa na linha de comando")
	}
	db, err := connect(ctx, *dsnFile)
	if err != nil {
		return err
	}
	defer db.Close()
	report, err := recovery.Run(ctx, db, options)
	if err != nil {
		return err
	}
	for _, table := range report.Recovered {
		fmt.Fprintf(out, "recuperada  %-32s %8d linha(s), iguais a origem\n", table.Name, table.Rows)
	}
	for _, table := range report.Missing {
		fmt.Fprintf(out, "DE FORA     %-32s %8d linha(s)\n", table.Name, table.Rows)
	}
	if options.DryRun {
		fmt.Fprintln(out, "Simulacao concluida: nada ficou escrito.")
	} else {
		fmt.Fprintf(out, "Base criada e integra em %s.\n", options.Dir)
	}
	if len(report.Missing) > 0 {
		fmt.Fprintf(out, "ATENCAO: %d tabela(s) com dados ainda nao passam para a base nova. Guarde o PostgreSQL.\n", len(report.Missing))
	}
	return nil
}

// connect abre a ligacao em modo so de leitura.
func connect(ctx context.Context, file string) (*sql.DB, error) {
	dsn := os.Getenv("BINDNET_MIGRATE_DSN")
	if file != "" {
		content, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		dsn = string(content)
	}
	if dsn = strings.TrimSpace(dsn); dsn == "" {
		return nil, errors.New("falta a ligacao: defina BINDNET_MIGRATE_DSN ou use --dsn-file")
	}
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		// O erro do analisador pode repetir o texto, com a senha.
		return nil, errors.New("a ligacao ao PostgreSQL esta mal escrita")
	}
	config.RuntimeParams["default_transaction_read_only"] = "on"
	db := stdlib.OpenDB(*config)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ligar ao PostgreSQL: %w", err)
	}
	return db, nil
}
