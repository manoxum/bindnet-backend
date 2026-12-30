package remotecontrol

// Uma sessao so com outro computador: o que a senha ou o PIN abrem, abre-se nos dois tipos (controlo
// e ecra externo), e encerrar um encerra o outro. A mesma credencial ja abria qualquer deles, por
// isso nao se concede nada a mais. Sem credencial («pedir e esperar») cada pedido e respondido a
// parte: quem aceita so da o que leu. Os celulares pedem eles proprios e ficam como estavam.

import (
	"context"
	"log"
	"slices"
	"time"
)

// Enter pede a sessao e, com a senha ou o PIN certo, abre tambem a do outro tipo.
func (s *Service) Enter(ctx context.Context, id string, terms Terms, password string) (Node, error) {
	node, err := s.Request(ctx, id, terms, password)
	if err == nil {
		s.alongside(ctx, id, terms, password)
	}
	return node, err
}

// Reenter e Adjust: entrar outra vez com a senha ou o PIN vale para os dois tipos.
func (s *Service) Reenter(ctx context.Context, id string, terms Terms, password string) (Node, error) {
	node, err := s.Adjust(ctx, id, terms, password)
	if err == nil {
		s.alongside(ctx, id, terms, password)
	}
	return node, err
}

// alongside falhar nao desfaz o que ja se abriu: a senha pode nao incluir o ecra, ou o outro
// Bindnet nao conhecer o outro tipo.
func (s *Service) alongside(ctx context.Context, id string, terms Terms, password string) {
	if password == "" || !terms.Screen && s.kind == Control {
		return
	}
	state, mobile, err := s.twin.standing(ctx, id)
	switch {
	case err != nil || mobile:
	case state == StateActive:
		_, err = s.twin.Adjust(ctx, id, terms, password)
	case state != StatePlanned && state != StatePendingOut:
		_, err = s.twin.Request(ctx, id, terms, password)
	}
	if err != nil {
		log.Printf("[backend] %s: não abriu junto: %v", s.twin.kind.label, err)
	}
}

// Leave encerra ou cancela e leva o outro tipo. Recusar um pedido recebido so recusa esse.
func (s *Service) Leave(ctx context.Context, id string) (Node, error) {
	before, mobile, err := s.standing(ctx, id)
	if err != nil {
		return Node{}, err
	}
	node, err := s.End(ctx, id)
	if err != nil || mobile || !slices.Contains([]string{StateActive, StatePendingOut, StatePlanned}, before) {
		return node, err
	}
	state, _, failed := s.twin.standing(ctx, id)
	if failed == nil && slices.Contains([]string{StateActive, StatePendingOut, StatePendingIn, StatePlanned}, state) {
		_, failed = s.twin.End(ctx, id)
	}
	if failed != nil {
		log.Printf("[backend] %s: não encerrou junto: %v", s.twin.kind.label, failed)
	}
	return node, nil
}

// standing e o estado de um acordo, contando o prazo, e se o no e um celular.
func (s *Service) standing(ctx context.Context, id string) (string, bool, error) {
	e, err := s.find(ctx, id)
	if err != nil {
		return "", false, err
	}
	return newNode(e.pairing, e.grant, time.Now()).State, e.pairing.Mobile, nil
}
