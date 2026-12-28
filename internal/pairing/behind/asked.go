package behind

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"time"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/reverse"
	"bindnet/backend/internal/pairing/sealed"
	"bindnet/backend/internal/pairing/store"
)

// Quem pede um emparelhamento e nao tem por onde receber a resposta (atras de um NAT, ou
// sem entrada pela internet) abre uma ligacao para ela, pelo mesmo canal do pedido. Vale
// o que vale o pedido: ate as pessoas confirmarem o codigo, ninguem provou nada.

// waits: o pedido foi feito por p.Role == issuer e ainda nao acabou.
func waits(p model.Pairing, role string) bool {
	return !p.Mobile && p.Role == role && !p.ConfirmExpired(time.Now()) &&
		(p.State == model.StateConfirming || p.State == model.StatePendingOut || p.State == model.StatePendingIn)
}

// wait mantem a ligacao de um pedido deste no.
func (s *Behind) wait(ctx context.Context, p model.Pairing) {
	if waits(p, model.RoleIssuer) && s.keeper.reserve(p.ID, 1, time.Now()) {
		go func() {
			ok := s.listenFor(ctx, p)
			s.keeper.release(p.ID)
			if ok {
				s.keeper.worked(p.ID)
			} else {
				s.keeper.failed(p.ID, time.Now())
			}
		}()
	}
}

// listenFor abre a ligacao e atende por ela o que o outro no disser do pedido p. Um no
// antigo nao a conhece. false: nenhum canal a aceitou.
func (s *Behind) listenFor(ctx context.Context, p model.Pairing) bool {
	me, err := s.Identity(ctx)
	if err != nil {
		return false
	}
	for _, channel := range netaddr.Ordered(p) {
		far := strings.HasPrefix(channel, "https://")
		if reverse.IsChannel(channel) || far && me.Gateway != "" {
			continue // ele chega ca pelo caminho que o pedido ja leva
		}
		stream, err := protocol.UpgradeAt(ctx, netaddr.Base(channel, s.PanelPort), p, announcePath, announceName, openWait)
		if err != nil {
			continue
		}
		hello, _ := json.Marshal(reverse.Hello{Fingerprint: me.Fingerprint, NodeName: me.NodeName, Version: s.Version, MinCompatible: s.MinCompatible})
		if _, err := stream.Write(hello); err != nil {
			stream.Close()
			continue
		}
		host := ""
		if !far {
			host, _, _ = net.SplitHostPort(channel)
		}
		until, cancel := context.WithCancel(ctx)
		go func() {
			defer cancel()
			for s.waiting(until, p.ID, model.RoleIssuer) {
				select {
				case <-until.Done():
					return
				case <-time.After(lookEvery):
				}
			}
		}()
		s.serve(until, sealed.Stream(stream), host, p.ID)
		cancel()
		return true
	}
	return false
}

func (s *Behind) waiting(ctx context.Context, id, role string) bool {
	p, err := store.Get(ctx, s.DB, id)
	return err == nil && waits(p, role)
}

// awaited recebe a ligacao por onde se responde a um pedido que este no recebeu. So a
// abre quem sabe o numero do pedido; ja com chave, tem de a provar.
func (s *Behind) awaited(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !protocol.UUIDPattern.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	p, err := store.Get(r.Context(), s.DB, id)
	switch {
	case err != nil || !waits(p, model.RoleReceiver), p.SharedKey != "" && !protocol.Verified(r, p, nil):
		http.NotFound(w, r)
		return
	case !strings.EqualFold(r.Header.Get("Upgrade"), announceName):
		http.Error(w, "pedido inválido", http.StatusBadRequest)
		return
	}
	stream, err := agentlink.SwitchTo(w, announceName)
	if err != nil {
		return
	}
	hello, err := readHello(stream)
	if err != nil || hello.Fingerprint != p.PeerFingerprint {
		stream.Close()
		return
	}
	s.watch(s.Ways.Reverse.Answer(id, hello, sealed.Stream(stream)), func(ctx context.Context) bool {
		return s.waiting(ctx, id, model.RoleReceiver)
	})
}
