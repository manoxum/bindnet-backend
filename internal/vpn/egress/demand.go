package egress

import (
	"context"
	"errors"
	"io"
)

// Gate liga o servico quando e preciso (ver vpn/ondemand).
type Gate interface {
	Ensure(context.Context)
	Running(context.Context) bool
	Hold() func()
}

var errStopped = errors.New("servico de VPN parado")

// OnDemand devolve um cliente que arranca o servico a cada pedido.
func (e *Client) OnDemand(gate Gate) *Client {
	out := *e
	out.gate, out.passive = gate, false
	return &out
}

// Passive devolve um cliente que so fala com o servico se ja estiver ligado:
// para as leituras de fundo, que senao o manteriam sempre de pe.
func (e *Client) Passive() *Client {
	out := *e
	out.passive = true
	return &out
}

// Running diz se ha a quem falar, sem arrancar nada.
func (e *Client) Running(ctx context.Context) bool {
	return e.gate == nil || e.gate.Running(ctx)
}

func (e *Client) ready(ctx context.Context) error {
	switch {
	case e.gate == nil:
		return nil
	case !e.passive:
		e.gate.Ensure(ctx)
	case !e.gate.Running(ctx):
		return errStopped
	}
	return nil
}

// heldStream liberta o servico quando o canal fecha.
type heldStream struct {
	io.ReadWriteCloser
	release func()
}

func (h heldStream) Close() error {
	defer h.release()
	return h.ReadWriteCloser.Close()
}

func (e *Client) hold(stream io.ReadWriteCloser) io.ReadWriteCloser {
	if e.gate == nil {
		return stream
	}
	return heldStream{stream, e.gate.Hold()}
}

// Healthy diz se o servico ja atende (rota /health, sem passar pelo Gate).
func (e *Client) Healthy(ctx context.Context) bool {
	direct := *e
	direct.gate = nil
	status, _, _, err := direct.Raw(ctx, "GET", "/health", nil)
	return err == nil && status < 500
}
