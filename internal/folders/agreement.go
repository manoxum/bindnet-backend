package folders

import (
	"context"
	"errors"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing"
)

// Message e o que os dois nos trocam em POST /{id}/folders (assinado).
type Message struct {
	Action    string `json:"action"` // offer | accept | end | route | terms
	ShareID   string `json:"shareId"`
	Name      string `json:"name,omitempty"`
	Write     bool   `json:"write,omitempty"`
	Minutes   int    `json:"minutes,omitempty"`
	Gateway   bool   `json:"gateway,omitempty"`
	Removable bool   `json:"removable,omitempty"`
}

var errTooOld = errors.New("o outro Bindnet ainda não tem pastas partilhadas; atualize-o")

func (s *Service) send(ctx context.Context, p pairing.Pairing, m Message) error {
	if p.Mobile { // o celular nao recebe ligacoes: le o que ha quando quer (ForPhone)
		return nil
	}
	err := s.peers.CallPeer(pairing.Repeatable(ctx), p, http.MethodPost, "/"+p.ID+"/folders", m, nil)
	// Um Bindnet antigo nao tem a rota; um novo que ja nao conhece a partilha
	// responde 410.
	if pairing.PeerStatus(err) == http.StatusNotFound {
		return errTooOld
	}
	return err
}

// Offer partilha uma pasta. O id vem do programa, que ja guardou qual: o caminho nunca chega.
func (s *Service) Offer(ctx context.Context, f Folder) (Folder, error) {
	// Uma unidade removivel nunca vai pelo gateway a partida.
	f.Direction, f.State, f.Linked, f.Gateway = Out, StatePendingOut, false, f.Gateway && !f.Removable
	if err := f.validate(); err != nil {
		return f, err
	}
	p, err := s.peers.LiveByID(ctx, f.PairingID)
	if err != nil {
		return f, err
	}
	if send, _ := s.peers.Directions(ctx); !send {
		return f, errors.New("este Bindnet não está a enviar serviços (modo da malha)")
	}
	if err := s.create(ctx, f); err != nil {
		return f, err
	}
	if err := s.send(ctx, p, Message{"offer", f.ID, f.Name, f.Write, f.Minutes, f.Gateway, f.Removable}); err != nil {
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
	if err := s.send(ctx, p, Message{Action: "accept", ShareID: id}); err != nil {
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

// SetGateway: o dono abre ou fecha o gateway. Fechar vale logo; abrir so depois de o outro saber.
func (s *Service) SetGateway(ctx context.Context, id string, on bool) (Folder, error) {
	f, p, err := s.find(ctx, id)
	if err != nil {
		return f, err
	}
	if f.Direction != Out || !f.open() {
		return f, errors.New("só quem partilha a pasta, enquanto a partilha valer, escolhe por onde ela passa")
	}
	tell := func() error { return s.send(ctx, p, Message{Action: "route", ShareID: id, Gateway: on}) }
	if on {
		if err := tell(); err != nil {
			return f, err
		}
	}
	f, err = s.update(ctx, id, func(f *Folder) error {
		if !f.open() {
			return errChanged
		}
		f.Gateway = on
		return nil
	})
	if err == nil && !on {
		// Quem estava ligado volta a ligar, agora so por onde se pode.
		s.relay.Cut(id)
		// O dono ja recusa o gateway; se o aviso nao chegar, o outro so fica sem saber.
		_ = tell()
	}
	return f, err
}
