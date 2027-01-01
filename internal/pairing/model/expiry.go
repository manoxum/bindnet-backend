package model

import (
	"strings"
	"time"
)

// Repartilha (saltos A->B->C): ao oferecer um servico, o dono (C) decide se o
// consumidor (B) o pode repartilhar a um terceiro (A). OfferReshare e o
// subconjunto da oferta que o consumidor pode repartilhar; sem permissao, o
// terceiro precisa do seu proprio emparelhamento com o dono.

// EffectiveExpiry e a validade que vale: a menor das duas (nil = sem prazo).
func (p Pairing) EffectiveExpiry() *time.Time {
	switch {
	case p.ExpiresAt == nil:
		return p.PeerExpiresAt
	case p.PeerExpiresAt == nil || p.ExpiresAt.Before(*p.PeerExpiresAt):
		return p.ExpiresAt
	default:
		return p.PeerExpiresAt
	}
}

// Live informa se o emparelhamento esta ativo e dentro da validade.
func (p Pairing) Live(now time.Time) bool {
	expiry := p.EffectiveExpiry()
	return p.State == StateActive && (expiry == nil || now.Before(*expiry))
}

// Status e o estado a mostrar: "expired" quando ativo mas fora de prazo.
func (p Pairing) Status(now time.Time) string {
	if p.State == StateActive && !p.Live(now) {
		return "expired"
	}
	return p.State
}

// ExpireOffer retira a oferta cuja validade passou, sem tocar no resto do
// emparelhamento.
func (p *Pairing) ExpireOffer(now time.Time) {
	if p.State != StateActive || p.OfferExpiresAt == nil || now.Before(*p.OfferExpiresAt) {
		return
	}
	p.OfferEnabled, p.OfferAll, p.OfferLocal, p.OfferServices, p.OfferReshare = false, false, false, []string{}, []string{}
}

// Offers informa se este no oferece name ao outro (nome exposto ou dentro
// de um nome exposto, para exposicoes de zona).
func (p Pairing) Offers(name string) bool {
	if !p.OfferEnabled {
		return false
	}
	return coveredBy(name, p.OfferServices)
}

// Reshares informa se este no deixa o outro repartilhar name.
func (p Pairing) Reshares(name string) bool {
	return p.OfferEnabled && coveredBy(name, p.OfferReshare)
}

func coveredBy(name string, services []string) bool {
	name = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
	for _, service := range services {
		if name == service || strings.HasSuffix(name, "."+service) {
			return true
		}
	}
	return false
}

// Covers informa se host e o servico ou esta dentro dele.
func Covers(service, host string) bool { return coveredBy(host, []string{service}) }

// PeerOffers informa se o outro no oferece name a este (nome oferecido ou
// dentro de um nome oferecido).
func PeerOffers(p Pairing, name string) bool {
	return p.PeerOfferEnabled && coveredBy(name, p.PeerOfferServices)
}

// PeerReshares informa se o outro no deixa este repartilhar name.
func PeerReshares(p Pairing, name string) bool {
	return p.PeerOfferEnabled && coveredBy(name, p.PeerOfferReshare)
}
