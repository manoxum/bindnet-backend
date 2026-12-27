package folders

import (
	"context"
	"errors"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing"
)

// message e o que os dois nos trocam em POST /{id}/folders (assinado).
type message struct {
	Action  string `json:"action"` // offer | accept | end
	ShareID string `json:"shareId"`
	Name    string `json:"name,omitempty"`
	Write   bool   `json:"write,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
}

var errTooOld = errors.New("o outro Bindnet ainda não tem pastas partilhadas; atualize-o")

func (s *Service) send(ctx context.Context, p pairing.Pairing, m message) error {
	err := s.peers.CallPeer(ctx, p, http.MethodPost, "/"+p.ID+"/folders", m, nil)
	// Um Bindnet antigo nao tem a rota; um novo que ja nao conhece a partilha
	// responde 410.
	if pairing.PeerStatus(err) == http.StatusNotFound {
		return errTooOld
	}
	return err
}

// Offer partilha uma pasta deste computador. O id vem do programa, que ja
// guardou que pasta e; aqui nunca chega o caminho.
func (s *Service) Offer(ctx context.Context, f Folder) (Folder, error) {
	f.Direction, f.State, f.Linked = Out, StatePendingOut, false
	if err := f.validate(); err != nil {
		return f, err
	}
	p, err := s.peers.LiveByID(ctx, f.PairingID)
	if err != nil {
		return f, err
	}
	if p.Mobile {
		return f, errors.New("ainda não se podem partilhar pastas com um celular")
	}
	if send, _ := s.peers.Directions(ctx); !send {
		return f, errors.New("este Bindnet não está a enviar serviços (modo da malha)")
	}
	if err := s.create(ctx, f); err != nil {
		return f, err
	}
	if err := s.send(ctx, p, message{"offer", f.ID, f.Name, f.Write, f.Minutes}); err != nil {
		_ = remove(ctx, s.db, f.ID)
		s.wake()
		return f, err
	}
	return f.seen(p, time.Now()), nil
}

// Accept aceita uma pasta do outro no e, com link, fa-la aparecer aqui.
func (s *Service) Accept(ctx context.Context, id string, link bool) (Folder, error) {
	f, p, err := s.find(ctx, id)
	if err != nil {
		return f, err
	}
	if f.State != StatePendingIn {
		return f, errors.New("já não há nada por aceitar nesta partilha")
	}
	if _, receive := s.peers.Directions(ctx); !receive {
		return f, errors.New("este Bindnet não está a receber serviços (modo da malha)")
	}
	if err := s.send(ctx, p, message{Action: "accept", ShareID: id}); err != nil {
		return f, err
	}
	return s.update(ctx, id, func(f *Folder) error {
		if f.State != StatePendingIn {
			return errChanged
		}
		f.activate(time.Now())
		f.Linked = link
		return nil
	})
}

// Link liga ou desliga a pasta neste computador, sem acabar com a partilha.
func (s *Service) Link(ctx context.Context, id string, on bool) (Folder, error) {
	if f, _, err := s.find(ctx, id); err != nil || on && f.State != StateActive {
		return f, errors.Join(err, errors.New("esta partilha já não está ativa"))
	}
	return s.update(ctx, id, func(f *Folder) error {
		if f.Direction != In {
			return errors.New("esta pasta já é deste computador")
		}
		f.Linked = on && f.State == StateActive
		return nil
	})
}

// End recusa, cancela ou encerra. Vale logo deste lado, com as ligacoes
// abertas cortadas; se o aviso nao chegar ao outro, o ciclo repete-o.
func (s *Service) End(ctx context.Context, id string) (Folder, error) {
	f, err := s.update(ctx, id, func(f *Folder) error {
		if f.open() {
			f.State, f.Notice = map[bool]string{true: StateDeclined, false: StateEnded}[f.State == StatePendingIn], true
		}
		f.Linked = false
		return nil
	})
	if err == nil && f.Notice {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			s.sendEnd(ctx, f)
		}()
	}
	return f, err
}

func (s *Service) sendEnd(ctx context.Context, f Folder) {
	p, err := s.peers.LiveByID(ctx, f.PairingID)
	if err == nil {
		// Uma resposta, seja qual for, ja chegou la; so a falta dela se repete.
		if err := s.send(ctx, p, message{Action: "end", ShareID: f.ID}); err != nil && pairing.PeerStatus(err) == 0 && !errors.Is(err, errTooOld) {
			return
		}
	}
	_, _ = s.update(ctx, f.ID, func(f *Folder) error {
		f.Notice = false
		return nil
	})
}
