package behind

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/reverse"
	"bindnet/backend/internal/pairing/sealed"
)

const (
	announcePath = "/announce"
	announceName = "bindnet-announce"
	reversePath  = "/reverse"
	reverseName  = "bindnet-reverse"
	maxHello     = 4 << 10
	helloWait    = 5 * time.Second
)

// RegisterPeerRoutes regista o que os nos atras de um NAT pedem a este.
func (s *Behind) RegisterPeerRoutes(mux *http.ServeMux) {
	s.api = mux
	mux.HandleFunc("GET /api/mesh/pairing"+announcePath, s.announced)
	mux.HandleFunc("GET /api/mesh/pairing/{id}"+announcePath, s.awaited)
	mux.HandleFunc("GET /api/mesh/pairing/{id}"+reversePath, s.park)
}

// announced recebe um no por emparelhar. Nao prova nada, por isso so vale da rede local,
// ha pouco lugar, nao toca em nenhum emparelhamento e acaba se o no ja estiver num.
func (s *Behind) announced(w http.ResponseWriter, r *http.Request) {
	me, err := s.Identity(r.Context())
	source, parsed := netip.ParseAddr(protocol.RequestSource(r))
	switch {
	case err != nil || !me.Visible: // localizacao desligada: como na busca
		http.NotFound(w, r)
		return
	case parsed != nil || !source.Unmap().IsPrivate():
		http.Error(w, "só na rede local", http.StatusForbidden)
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
	if err != nil || hello.Fingerprint == me.Fingerprint {
		stream.Close()
		return
	}
	link, ok := s.Ways.Reverse.Announce(hello, source.Unmap().String(), sealed.Stream(stream))
	if !ok {
		stream.Close()
		return
	}
	log.Printf("[backend] %s anunciou-se de %s, atras de um NAT", hello.NodeName, link.Source)
	s.watch(link, func(ctx context.Context) bool { return !s.paired(ctx, link.Fingerprint) })
}

func readHello(stream io.ReadCloser) (reverse.Hello, error) {
	limit := time.AfterFunc(helloWait, func() { stream.Close() })
	defer limit.Stop()
	var hello reverse.Hello
	// O outro lado so volta a falar quando lhe perguntam: nada fica por ler no decoder.
	if err := json.NewDecoder(io.LimitReader(stream, maxHello)).Decode(&hello); err != nil {
		return hello, err
	}
	if !protocol.FingerprintPattern.MatchString(hello.Fingerprint) {
		return hello, model.ErrNotFound
	}
	hello.NodeName = model.CleanName(hello.NodeName)
	hello.Version, hello.MinCompatible = short(hello.Version), short(hello.MinCompatible)
	return hello, nil
}

func short(text string) string {
	text = strings.TrimSpace(text)
	return text[:min(len(text), 32)]
}

// park guarda uma ligacao de um no emparelhado. O pedido vem assinado, por dentro do TLS
// deste no.
func (s *Behind) park(w http.ResponseWriter, r *http.Request) {
	p, err := s.SignedLive(r, r.PathValue("id"), nil)
	switch {
	case err != nil:
		s.RefuseEnded(w, r, r.PathValue("id"), http.StatusUnauthorized)
		http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
		return
	case p.Mobile || !strings.EqualFold(r.Header.Get("Upgrade"), reverseName):
		http.Error(w, "pedido inválido", http.StatusBadRequest)
		return
	case protocol.RequestSource(r) == "": // a vista do servidor do gateway, nunca
		http.Error(w, "só por dentro do TLS deste Bindnet", http.StatusForbidden)
		return
	}
	medium := s.Gate.PeerMedium(r.Context(), r, p)
	if medium != media.P2P && medium != media.Gateway {
		medium = media.Network // um cabo tambem e rede local
	}
	stream, err := agentlink.SwitchTo(w, reverseName)
	if err != nil {
		return
	}
	if _, ok := s.Ways.Reverse.Park(p.ID, medium, stream); !ok {
		stream.Close()
	}
}
