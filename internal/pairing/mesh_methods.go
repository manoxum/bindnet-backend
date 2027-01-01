package pairing

import (
	"context"
	"io"
	"net/http"
	"slices"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/protocol"
)

// LiveByID devolve o emparelhamento se estiver vivo.
func (s *Service) LiveByID(ctx context.Context, id string) (Pairing, error) {
	return s.e.Node.LiveByID(ctx, id)
}

// SignedLive confere um pedido assinado de um no vivo.
func (s *Service) SignedLive(r *http.Request, id string, body []byte) (Pairing, error) {
	return s.e.Node.SignedLive(r, id, body)
}

// RefuseEnded prova a recusa a quem ja nao esta emparelhado (ver node.RefuseEnded).
func (s *Service) RefuseEnded(w http.ResponseWriter, r *http.Request, id string, status int) {
	s.e.Node.RefuseEnded(w, r, id, status)
}

// SignedMobile confere um pedido assinado de um celular.
func (s *Service) SignedMobile(r *http.Request, id string, body []byte) (Pairing, error) {
	return s.e.Phones.SignedMobile(r, id, body)
}

// MobileLive diz se o celular continua servido por este no.
func (s *Service) MobileLive(ctx context.Context, id string) (Pairing, bool) {
	return s.e.Phones.MobileLive(ctx, id)
}

// PeerServiceMedia sao os meios que cada outro no aceita para os servicos dele.
func (s *Service) PeerServiceMedia(ctx context.Context) (map[string][]string, error) {
	return media.PeerServices(ctx, s.e.Node.DB)
}

// DirectServices sao os nos com quem os servicos podem ir pela internet direta.
func (s *Service) DirectServices(ctx context.Context) (map[string]bool, error) {
	return media.DirectServices(ctx, s.e.Node.DB)
}

// MediaChanged faz valer ja uma mudanca nos meios aceites e avisa o outro no.
func (s *Service) MediaChanged(p Pairing) {
	s.e.Node.Changed()
	if p.State == StateActive && !p.Mobile {
		s.e.Node.PushChanged(p)
	}
}

// DialPeer abre uma ligacao de bytes ao outro no pela ligacao direta, por uma que ele tenha
// aberto ate aqui, ou pelo gateway dele.
func (s *Service) DialPeer(ctx context.Context, p Pairing, suffix, name string) (io.ReadWriteCloser, error) {
	// Uma ligacao que passa por outros nos so serve se o gateway dele nao responder.
	last := p.PeerGateway != "" && s.e.Meet.Up(p.ID) && !s.e.Meet.Direct(p.ID)
	if last {
		if stream, err := protocol.Upgrade(ctx, p.PeerGateway, s.e.Node.PanelPort, p, suffix, name, 15*time.Second); err == nil {
			return stream, nil
		}
	}
	stream, err := s.e.Meet.Dial(ctx, p, suffix, name)
	if err == nil {
		return stream, nil
	}
	if suffix == "/agent" && s.e.Node.Ways.Opened(p.ID) {
		if stream, err = s.e.Node.Ways.Upgrade(ctx, p, suffix, name, 15*time.Second); err == nil {
			return stream, nil
		}
	}
	if p.PeerGateway == "" || last {
		return nil, err
	}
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
	s.e.Locate = locate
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
