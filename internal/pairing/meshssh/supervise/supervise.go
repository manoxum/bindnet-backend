// Package supervise volta a perguntar, enquanto uma sessao dura, se ela ainda e
// permitida. Perguntar apanha todos os caminhos (revogar, prazo, modo da malha,
// SSH retirado, sair do painel), mesmo os que venham a ser criados.
package supervise

import (
	"context"
	"time"
)

const (
	every = time.Second
	// Sem conseguir confirmar durante este tempo, a sessao fecha.
	maxFailures = 10
)

// Unconfirmed e o motivo quando a base deixa de responder.
const Unconfirmed = "unconfirmed"

// Check devolve o motivo para fechar ("" = continua).
type Check func(ctx context.Context) (reason string, err error)

// Until so volta quando a sessao deixa de ser permitida (com o motivo) ou
// quando ctx acaba (motivo vazio).
func Until(ctx context.Context, check Check) string { return until(ctx, every, check) }

func until(ctx context.Context, interval time.Duration, check Check) string {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	failures := 0
	for {
		reason, err := once(ctx, interval, check)
		switch {
		case ctx.Err() != nil:
			return ""
		case err != nil:
			if failures++; failures >= maxFailures {
				return Unconfirmed
			}
		case reason != "":
			return reason
		default:
			failures = 0
		}
		select {
		case <-ctx.Done():
			return ""
		case <-ticker.C:
		}
	}
}

// once limita cada pergunta: uma base presa conta como falha.
func once(ctx context.Context, limit time.Duration, check Check) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	return check(ctx)
}
