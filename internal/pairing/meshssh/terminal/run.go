package terminal

import (
	"context"
	"errors"
	"time"

	"golang.org/x/crypto/ssh"

	"bindnet/backend/internal/pairing/meshssh/terminal/flow"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/store"
)

// run leva o terminal do primeiro ao ultimo byte e devolve porque acabou.
func (v *visit) run(ctx context.Context) *ending {
	request, pairing, ok := v.first()
	if !ok {
		return because("identity")
	}
	release, ok := v.slots.Take(pairing)
	if !ok {
		return because("limit")
	}
	defer release()
	p, err := store.Get(ctx, v.DB, pairing)
	if err != nil {
		return because("pairing")
	}
	// Desde ja, para um fim durante a espera pela aprovacao tambem valer.
	go v.supervise(ctx, p)
	go v.read()
	v.notify(flow.Notice{Type: flow.TypeWaiting})
	opened, err := v.connect(ctx, p, request)
	if err != nil {
		why := v.cause(ctx, v.failure(err))
		v.record(v.user, "mesh_terminal_refused", v.details(p, request.Username, map[string]any{"reason": why.reason}))
		return why
	}
	defer opened.client.Close()
	return v.serve(ctx, p, request, opened)
}

// serve acompanha uma sessao aberta e deixa na auditoria quem, onde, quando e
// durante quanto tempo; nunca o que passou por ela.
func (v *visit) serve(ctx context.Context, p model.Pairing, request flow.Request, opened *shell) *ending {
	started := time.Now()
	v.record(v.user, "mesh_terminal_opened", v.details(p, request.Username, map[string]any{}))
	v.pulse.touch()
	v.notify(flow.Notice{Type: flow.TypeReady})
	go func() {
		// Um erro aqui e a sessao a acabar: quem diz como acabou e o Wait.
		_ = v.input.Run(ctx, opened.stdin, func(n int) { v.notify(flow.Notice{Type: flow.TypeTaken, Bytes: n}) })
	}()
	go v.follow(ctx, opened)
	go v.watchIdle(ctx)
	err := opened.session.Wait()
	why := because("ended")
	var exit *ssh.ExitError
	if err != nil && !errors.As(err, &exit) {
		why = because("lost") // sem codigo de saida: a ligacao caiu ou foi cortada
	}
	why = v.cause(ctx, why)
	v.record(v.user, "mesh_terminal_closed", v.details(p, request.Username, map[string]any{
		"reason": why.reason, "startedAt": started.UnixMilli(), "seconds": int(time.Since(started).Seconds()),
	}))
	return why
}

// cause prefere o motivo de quem mandou fechar ao erro que isso provocou.
func (v *visit) cause(ctx context.Context, fallback *ending) *ending {
	var why *ending
	if errors.As(context.Cause(ctx), &why) {
		return why
	}
	return fallback
}

func (v *visit) details(p model.Pairing, account string, extra map[string]any) map[string]any {
	extra["id"], extra["peer"], extra["account"], extra["address"] = p.ID, p.PeerName, account, v.address()
	return extra
}
