package behind

import (
	"context"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/reverse"
)

const (
	// Procurar acima custa uns segundos e pergunta a uma rede inteira: sem ninguem, cada vez
	// menos; uma rede nova volta ao principio.
	firstLook  = 30 * time.Second
	longLook   = 10 * time.Minute
	networkAge = 10 * time.Second
	longLast   = time.Minute
)

// showing sao os anuncios abertos e quando se volta a procurar.
type showing struct {
	mu    sync.Mutex
	open  map[string]bool
	next  time.Time
	pause time.Duration
}

// restart volta a procurar ja: a rede deste computador mudou.
func (s *showing) restart() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.next, s.pause = time.Time{}, firstLook
}

// due diz se e altura de procurar, e marca a vez seguinte.
func (s *showing) due(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.open) > 0 || now.Before(s.next) {
		return false
	}
	s.next, s.pause = now.Add(s.pause), min(2*s.pause, longLook)
	return true
}

// during corre show enquanto o anuncio durar. Um que durou volta a procurar-se depressa;
// um recusado logo, nao.
func (s *showing) during(address string, show func()) {
	s.mu.Lock()
	s.open[address] = true
	s.mu.Unlock()
	started := time.Now()
	show()
	s.mu.Lock()
	delete(s.open, address)
	s.mu.Unlock()
	if time.Since(started) > longLast {
		s.restart()
	}
}

// announce mostra este no aos Bindnets que estao acima dele, enquanto a localizacao
// estiver ligada e nao houver emparelhamento com eles.
func (s *Behind) announce(ctx context.Context) {
	if s.Upstream == nil {
		return
	}
	state := &showing{open: map[string]bool{}, pause: firstLook}
	network := ""
	for {
		if info, ok := netaddr.LookupHost(ctx, ""); ok {
			if now := strings.Join(slices.Sorted(slices.Values(info.Addresses)), ","); now != network {
				network = now
				state.restart()
			}
		}
		if me, err := s.Identity(ctx); err == nil && me.Visible && state.due(time.Now()) {
			found, _ := s.Upstream(ctx) // num computador sem esta pesquisa nao ha ninguem
			for _, one := range found {
				if one.Fingerprint != me.Fingerprint && !s.paired(ctx, one.Fingerprint) {
					go state.during(one.Address, func() { s.show(ctx, one) })
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(networkAge):
		}
	}
}

// paired: ja ha emparelhamento com esse no. Na duvida, sim: nao se anuncia.
func (s *Behind) paired(ctx context.Context, fingerprint string) bool {
	active, err := s.ActiveWith(ctx, fingerprint)
	return err != nil || active
}

// show anuncia este no a found e atende o que ele pedir, ate a ligacao acabar, a
// localizacao se desligar ou os dois ficarem emparelhados.
func (s *Behind) show(ctx context.Context, found model.Found) {
	host, _, err := net.SplitHostPort(found.Address)
	if err != nil {
		return
	}
	me, err := s.Identity(ctx)
	if err != nil {
		return
	}
	conn, err := greet(ctx, net.JoinHostPort(host, s.PanelPort), reverse.Hello{Fingerprint: me.Fingerprint, NodeName: me.NodeName, Version: s.Version, MinCompatible: s.MinCompatible})
	if err != nil {
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		defer cancel()
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(networkAge):
			}
			now, err := s.Identity(ctx)
			if err != nil || !now.Visible || s.paired(ctx, found.Fingerprint) {
				return
			}
		}
	}()
	s.serve(ctx, conn, host, "")
}
