package mobile

import (
	"context"
	"net"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing/invites"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
)

// Invite e o que o painel poe no QR para o app saber onde pedir.
type Invite struct {
	Version      int      `json:"v"`
	NodeName     string   `json:"name"`
	Fingerprint  string   `json:"fingerprint"`
	Gateway      string   `json:"gateway,omitempty"`
	Channels     []string `json:"channels"`
	DiscoverPort string   `json:"discoverPort"`
	// CAKey (resumo da chave da CA) e Secret (uso unico, ate ExpiresAt) fazem o
	// celular e o computador conferirem-se sem codigo. So existem no QR: nunca em
	// registos, nem para quem nao tem sessao no painel.
	CAKey string `json:"caKey"`
	// P2P e o endereco por onde a internet ve este computador, so enquanto o QR
	// esta a mostra; vazio com a internet direta desligada.
	P2P       string    `json:"p2p,omitempty"`
	Secret    string    `json:"secret"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// DirectInvite e a internet direta vista pelo QR (ver meet).
type DirectInvite interface {
	Invite(context.Context) string
	Show()
	Hide()
}

// Invite devolve os dados de convite deste Bindnet. Os canais seguem mesmo
// com a localizacao desligada: o convite e um ato explicito do dono.
func (s *Phones) Invite(ctx context.Context) (Invite, error) {
	me, err := s.Identity(ctx)
	if err != nil {
		return Invite{}, err
	}
	invite := Invite{Version: 2, NodeName: me.NodeName, Fingerprint: me.Fingerprint, Gateway: me.Gateway, DiscoverPort: me.DiscoverPort, Channels: hostChannels(ctx, me)}
	if invite.CAKey, err = invites.CAKey(me.CA); err != nil {
		return Invite{}, err
	}
	invite.Secret, invite.ExpiresAt = s.Invites.New(time.Now())
	if s.Direct != nil {
		invite.P2P = s.Direct.Invite(ctx)
	}
	return invite, nil
}

// hostChannels sao os enderecos deste computador na rede local.
func hostChannels(ctx context.Context, me protocol.Identity) []string {
	channels := []string{}
	if info, ok := netaddr.LookupHost(ctx, ""); ok {
		for _, address := range info.Addresses {
			channels = append(channels, net.JoinHostPort(address, me.DiscoverPort))
		}
	}
	return netaddr.Clean(channels)
}

// SignedMobile confere um pedido assinado vindo de um celular emparelhado e
// devolve o emparelhamento dele, vivo e com o envio da malha ligado.
func (s *Phones) SignedMobile(r *http.Request, id string, body []byte) (model.Pairing, error) {
	p, err := s.LiveByID(r.Context(), id)
	if err != nil || !p.Mobile || !protocol.Verified(r, p, body) {
		return model.Pairing{}, model.ErrNotLive
	}
	if !s.MeshMode(r.Context()).CanSend() {
		return model.Pairing{}, model.ErrMeshOff
	}
	return p, nil
}

// MobileLive diz se o celular continua emparelhado e servido por este no.
func (s *Phones) MobileLive(ctx context.Context, id string) (model.Pairing, bool) {
	p, err := s.LiveByID(ctx, id)
	return p, err == nil && p.Mobile && s.MeshMode(ctx).CanSend()
}
