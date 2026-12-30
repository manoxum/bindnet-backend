package push

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/url"
	"time"

	"bindnet/backend/internal/notify/push/webpush"
	"bindnet/backend/internal/trace"
)

func (s *Service) sendLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case d := <-s.jobs:
			if wait, again := s.attempt(ctx, d); again {
				d.attempt++
				// pending continua contado: a repeticao ocupa o seu lugar.
				time.AfterFunc(wait, func() { s.jobs <- d })
				continue
			}
			s.pending.Add(-1)
		}
	}
}

// attempt faz uma entrega e diz se, e quando, vale a pena repeti-la.
func (s *Service) attempt(ctx context.Context, d delivery) (time.Duration, bool) {
	left := time.Until(d.expires)
	if left <= 0 {
		return 0, false
	}
	// Volta a ler a cada tentativa: pode ter sido retirada entretanto.
	r, err := find(ctx, s.db, d.subscription)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			log.Printf("[backend] push: falha ao ler a inscricao: %v", err)
		}
		return 0, false
	}
	err = s.send(ctx, r, d.body, left, d.urgent)
	var temporary *webpush.Temporary
	if !errors.As(err, &temporary) || d.attempt >= len(s.retries) {
		return 0, false
	}
	wait := max(temporary.After, s.retries[d.attempt])
	return wait, wait < time.Until(d.expires)
}

// send entrega uma mensagem e regista o resultado na inscricao.
func (s *Service) send(ctx context.Context, r row, body []byte, ttl time.Duration, urgent bool) error {
	// O fim da sessao ja apaga a inscricao; isto cobre o resto (senha mudada,
	// falha do banco nesse momento).
	if !s.admin.RefActive(r.sessionRef) {
		s.remove(ctx, r.id)
		return errUnknown
	}
	err := s.client.Send(ctx, r.sub, body, ttl, urgent)
	reportSent(r, len(body), err)
	switch {
	case err == nil:
		_, _ = s.db.ExecContext(ctx, `UPDATE push_subscriptions SET last_ok_at = CURRENT_TIMESTAMP, last_error = '' WHERE id = $1`, r.id)
	case errors.Is(err, webpush.ErrGone):
		s.remove(ctx, r.id)
	default:
		log.Printf("[backend] push para o dispositivo %d: %v", r.id, err)
		_, _ = s.db.ExecContext(ctx, `UPDATE push_subscriptions SET last_error = $2 WHERE id = $1`, r.id, err.Error())
	}
	return err
}

// reportSent leva ao rasto a entrega: aparelho e servidor, nunca o aviso.
func reportSent(r row, size int, err error) {
	sent := trace.Event{Channel: "notify", Action: "sent", Direction: trace.Out, Result: "ok", Object: "push",
		DeviceName: r.label, Size: int64(size), Moved: int64(size)}
	if endpoint, parsed := url.Parse(r.sub.Endpoint); parsed == nil {
		sent.Details = map[string]any{"host": endpoint.Hostname()}
	}
	if err != nil {
		sent.Result, sent.Moved = "failed", 0
	}
	trace.Report(sent)
}

func (s *Service) remove(ctx context.Context, id int64) {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE id = $1`, id); err != nil {
		log.Printf("[backend] push: falha ao retirar uma inscricao: %v", err)
	}
}

func (s *Service) endSession(ref string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE session_ref = $1`, ref); err != nil {
		log.Printf("[backend] push: falha ao retirar a inscricao da sessao terminada: %v", err)
	}
}

// clean tira as inscricoes de sessoes que ja nao valem.
func (s *Service) clean(ctx context.Context) {
	_, _ = s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE seen_at < CURRENT_TIMESTAMP - make_interval(days => $1)`, idleDays)
	rows, err := list(ctx, s.db)
	if err != nil {
		log.Printf("[backend] push: falha ao rever as inscricoes: %v", err)
		return
	}
	for _, r := range rows {
		if !s.admin.RefActive(r.sessionRef) {
			s.remove(ctx, r.id)
		}
	}
}
