package model

import (
	"time"

	"bindnet/backend/internal/pairing/path"
	"bindnet/backend/internal/pairing/signing"
)

// Public e a vista mostrada no painel (estado real, prazo efetivo, codigo).
type Public struct {
	Pairing
	Status string `json:"status"`
	// PeerWish: o que o celular quer, num pedido por decidir.
	PeerWish         *Wish      `json:"peerWish,omitempty"`
	EffectiveExpires *time.Time `json:"effectiveExpiresAt,omitempty"`
	// VerificationCode compara-se nos dois lados; em "confirming" sem codigo,
	// falta o celular mostrar o numero dele.
	VerificationCode string `json:"verificationCode,omitempty"`
	// VerifiedBy: "code", "invite" (QR), ou vazio nos anteriores a isto.
	VerifiedBy     string     `json:"verifiedBy,omitempty"`
	ConfirmedHere  bool       `json:"confirmedHere,omitempty"`
	ConfirmedThere bool       `json:"confirmedThere,omitempty"`
	ConfirmUntil   *time.Time `json:"confirmUntil,omitempty"`
	// Way: o caminho por que se encontraram e as alternativas; vazio nos anteriores a isto.
	Way *path.View `json:"way,omitempty"`
}

func (p Pairing) Public(now time.Time) Public {
	view := Public{Pairing: p, Status: p.Status(now), EffectiveExpires: p.EffectiveExpiry()}
	view.VerificationCode, view.VerifiedBy, view.ConfirmUntil = p.Handshake.Code, p.Handshake.Method, p.Handshake.Until
	view.Way = p.Handshake.Way.View()
	view.ConfirmedHere, view.ConfirmedThere = p.Handshake.Here, p.Handshake.There
	if p.Handshake.Method == "" && p.SharedKey != "" && p.PublicKey != "" && p.PeerPublicKey != "" {
		view.VerificationCode = signing.VerificationCode(p.PublicKey, p.PeerPublicKey)
	}
	if view.Channels == nil {
		view.Channels = []string{}
	}
	if view.OfferReshare == nil {
		view.OfferReshare = []string{}
	}
	if view.PeerOfferReshare == nil {
		view.PeerOfferReshare = []string{}
	}
	if view.ManualChannels == nil {
		view.ManualChannels = []string{}
	}
	return view
}
