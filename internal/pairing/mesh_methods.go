package pairing

import (
	"context"
	"io"
	"net/http"
	"slices"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
)

// LiveByID devolve o emparelhamento se estiver vivo.
func (s *Service) LiveByID(ctx context.Context, id string) (Pairing, error) {
	return s.e.Node.LiveByID(ctx, id)
}

// PeerBases devolve as bases da API do outro no, por ordem.
func (s *Service) PeerBases(p Pairing) []string {
	return s.e.Node.PeerBases(p)
}

// SignedLive confere um pedido assinado de um no vivo.
func (s *Service) SignedLive(r *http.Request, id string, body []byte) (Pairing, error) {
	return s.e.Node.SignedLive(r, id, body)
}

// SignedMobile confere um pedido assinado de um celular.
func (s *Service) SignedMobile(r *http.Request, id string, body []byte) (Pairing, error) {
	return s.e.Phones.SignedMobile(r, id, body)
}

// MobileLive diz se o celular continua servido por este no.
func (s *Service) MobileLive(ctx context.Context, id string) (Pairing, bool) {
	return s.e.Phones.MobileLive(ctx, id)
}

// CallPeer faz um pedido JSON assinado ao outro no.
func (s *Service) CallPeer(ctx context.Context, p Pairing, method, suffix string, body, out any) error {
	return s.e.Node.CallPeer(ctx, p, method, suffix, body, out)
}

// PeerServiceMedia sao os meios que cada outro no aceita para os servicos dele.
func (s *Service) PeerServiceMedia(ctx context.Context) (map[string][]string, error) {
	return media.PeerServices(ctx, s.e.Node.DB)
}

// MediaChanged faz valer ja uma mudanca nos meios aceites e avisa o outro no.
func (s *Service) MediaChanged(p Pairing) {
	s.e.Node.Changed()
	if p.State == StateActive && !p.Mobile {
		s.e.Node.PushChanged(p)
	}
}

// DialPeer abre uma ligacao de bytes ao outro no pelo gateway dele.
func (s *Service) DialPeer(ctx context.Context, p Pairing, suffix, name string) (io.ReadWriteCloser, error) {
	return protocol.Upgrade(ctx, p.PeerGateway, s.e.Node.PanelPort, p, suffix, name, 15*time.Second)
}

// Notify avisa o dono no centro de notificacoes.
func (s *Service) Notify(title, message string, external bool) {
	s.e.Node.Notify(title, message, external)
}

// SetNotifier liga as notificacoes.
func (s *Service) SetNotifier(n Notifier) {
	s.e.Node.SetNotifier(n)
}

// SetCatalog liga o catalogo.
func (s *Service) SetCatalog(c Catalog) {
	s.e.Node.SetCatalog(c)
}

// SetLocator liga a busca na rede.
func (s *Service) SetLocator(locate Locator) {
	s.e.Reconciler.SetLocator(locate)
}

// StartSyncLoop confirma periodicamente o estado dos emparelhamentos.
func (s *Service) StartSyncLoop(ctx context.Context, interval time.Duration) {
	s.e.Relay.Announce(ctx) // ponto de partida: daqui em diante so se avisa o que mudar
	s.e.Reconciler.StartSyncLoop(ctx, interval)
}

// SetPhoneLocator liga a busca de celulares.
func (s *Service) SetPhoneLocator(locate Locator) {
	s.e.Phones.SetPhoneLocator(locate)
}

// SetLeafSigner liga a emissao de certificados.
func (s *Service) SetLeafSigner(sign LeafSigner) {
	s.e.Phones.SetLeafSigner(sign)
}

// StartSSH repoe as portas locais guardadas.
func (s *Service) StartSSH(ctx context.Context) {
	s.e.SSH.StartSSH(ctx)
}

// DecideSSH aprova ou nega um pedido pendente.
func (s *Service) DecideSSH(id int64, approve bool) error {
	return s.e.SSH.DecideSSH(id, approve)
}

// DialAny abre uma ligacao de bytes ao outro no pelo primeiro canal que servir:
// os diretos primeiro, o gateway no fim.
func (s *Service) DialAny(ctx context.Context, p Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, error) {
	err := error(ErrNotLive)
	for _, channel := range netaddr.Ordered(p) {
		var stream io.ReadWriteCloser
		if stream, err = protocol.Upgrade(ctx, channel, s.e.Node.PanelPort, p, suffix, name, patience); err == nil {
			return stream, nil
		}
		if ctx.Err() != nil {
			break
		}
	}
	return nil, err
}

// AcceptsMedium diz se o dono deixa usar os servicos deste no por este meio.
func (s *Service) AcceptsMedium(ctx context.Context, id, medium string) bool {
	rules, err := media.Get(ctx, s.e.Node.DB, id)
	return err == nil && slices.Contains(rules.Services, medium)
}

// Directions diz se a malha esta a enviar e a receber servicos.
func (s *Service) Directions(ctx context.Context) (send, receive bool) {
	mode := s.e.Node.MeshMode(ctx)
	return mode.CanSend(), mode.CanReceive()
}
