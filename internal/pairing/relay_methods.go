package pairing

import (
	"context"
	"net/http"

	"bindnet/backend/internal/pairing/access"
	"bindnet/backend/internal/pairing/relay"
	"bindnet/backend/internal/pairing/signing"
)

type (
	RelayGrant   = access.Grant
	RelayRefusal = access.Refusal
	RelayChoice  = relay.Choice
	RelayLink    = relay.Link
	RelayRoute   = relay.Route
	RelayTarget  = relay.Target
	RelayUse     = access.Use
)

const (
	HeaderRelayTo  = signing.HeaderRelayTo
	HeaderRelayFor = signing.HeaderRelayFor
)

// Repass autoriza um pedido de um par a um servico de outro dono.
func (s *Service) Repass(ctx context.Context, r *http.Request) (RelayGrant, error) {
	return s.e.Gate.Repass(ctx, r)
}

// RenewRelay volta a conferir um repasse em curso.
func (s *Service) RenewRelay(ctx context.Context, grant RelayGrant) (RelayGrant, error) {
	return s.e.Gate.Renew(ctx, grant)
}

// RelayLinks e o que este no repassa, e porque algum esta parado.
func (s *Service) RelayLinks(ctx context.Context) ([]RelayLink, error) { return s.e.Relay.Links(ctx) }

// RelayChoices e o que os outros donos o deixam repassar.
func (s *Service) RelayChoices(ctx context.Context) ([]RelayChoice, error) {
	return s.e.Relay.Choices(ctx)
}

// RelayRoutes e o que chega a este no por intermedio de um par.
func (s *Service) RelayRoutes(ctx context.Context) ([]RelayRoute, error) {
	return s.e.Relay.Routes(ctx)
}

// RelayTargets e quem usa os servicos deste no por intermedio de um par.
func (s *Service) RelayTargets(ctx context.Context) ([]RelayTarget, error) {
	return s.e.Relay.Targets(ctx)
}

// RelayUse conta os acessos de um desses nos.
func (s *Service) RelayUse(t RelayTarget) RelayUse {
	return s.e.Gate.Relayed.Of(t.Via.ID, t.Service, t.Fingerprint)
}

// SetRelay troca o que este no repassa a um par.
func (s *Service) SetRelay(ctx context.Context, id string, wanted []RelayChoice) error {
	return s.e.Relay.Set(ctx, id, wanted)
}

// StopRelay deixa ja de repassar um servico a um par.
func (s *Service) StopRelay(ctx context.Context, id, service string) error {
	return s.e.Relay.Stop(ctx, id, service)
}

// AfterChange junta quem reage a cada mudanca nos emparelhamentos.
func (s *Service) AfterChange(react func()) { s.e.Node.AfterChange(react) }
