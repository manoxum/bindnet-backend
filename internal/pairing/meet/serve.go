package meet

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"regexp"
	"strings"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing/behind"
	"bindnet/backend/internal/pairing/meet/linklog"
	"bindnet/backend/internal/pairing/meet/rules"
	"bindnet/backend/internal/pairing/path"
	"bindnet/backend/internal/pairing/sealed"
)

const (
	prefix    = "/_bindnet/pairing"
	maxBody   = 64 << 10
	maxAtOnce = 6 // pedidos ao mesmo tempo de quem ainda nao provou nada
)

// introductions apresentam os agentes dos dois, com pedidos assinados.
var introductions = regexp.MustCompile(`^/[0-9a-f-]{36}/(agent|services)$`)
var acceptedRoute = regexp.MustCompile(`^/[0-9a-f-]{36}/accept$`)

// serve atende os fios que o outro lado abre.
func (s *Service) serve(l *link) {
	handler, turns := linklog.Traced(about(l), s.handler(l)), make(chan struct{}, maxAtOnce)
	for {
		stream, err := l.conn.Accept(context.Background())
		if err != nil {
			return
		}
		s.mu.Lock()
		proved := l.wire != nil || l.phone != ""
		s.mu.Unlock()
		if !proved {
			select {
			case turns <- struct{}{}:
			default:
				stream.Close()
				continue
			}
		}
		go func() {
			if !proved {
				defer func() { <-turns }()
			}
			behind.Serve(context.Background(), stream, handler)
		}()
	}
}

func (s *Service) handler(l *link) http.Handler {
	steps := s.Behind.Steps("", "")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, _ := strings.CutPrefix(r.URL.Path, prefix)
		switch {
		case r.Method == http.MethodPost && path == "/inbox":
			s.inbox(l, steps, w, r)
		case r.Method == http.MethodGet && l.peer.Phone && acceptedRoute.MatchString(path):
			s.Behind.Forward(w, r, path, "")
		case r.Method == http.MethodGet && strings.HasSuffix(path, sealed.Suffix):
			s.wired(l, w, r, path)
		case r.Method == http.MethodGet && introductions.MatchString(path):
			id, suffix, _ := strings.Cut(path[1:], "/")
			if l != s.proved(id) || !rules.Presents(r.Context(), s.DB, id, "/"+suffix, l.medium()) {
				http.Error(w, "este computador não aceita esta sessão pela internet direta", http.StatusForbidden)
				return
			}
			s.Behind.Forward(w, r, path, "")
		default:
			steps.ServeHTTP(w, r)
		}
	})
}

// inbox entrega um pedido de emparelhamento e lembra-se de que a resposta vai por aqui.
func (s *Service) inbox(l *link, steps http.Handler, w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	var request struct {
		ID          string `json:"id"`
		Fingerprint string `json:"fingerprint"`
	}
	if err != nil || json.Unmarshal(body, &request) != nil || request.Fingerprint != l.peer.Fingerprint {
		http.Error(w, "pedido inválido", http.StatusBadRequest)
		return
	}
	r = r.WithContext(path.Arriving(r.Context(), path.Direct(l.conn.Remote())))
	r.Body = io.NopCloser(bytes.NewReader(body))
	said := &linklog.Recorded{ResponseWriter: w}
	steps.ServeHTTP(said, r)
	if said.Code != 0 && said.Code != http.StatusOK {
		return
	}
	s.Ways.Reverse.Asked(request.ID, l.over)
	if l.peer.Phone {
		s.PhoneAsked(request.ID)
	}
	at := l.conn.Remote().Addr()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.meetings {
		if m.expects(at, l.peer.Fingerprint) && (m.State == Seeking || m.State == Received) {
			m.PeerName, m.PairingID = l.peer.NodeName, request.ID
			m.end(Received, "")
		}
	}
}

// wired leva um fio de um no emparelhado ao canal direto deste, onde tudo pede o token. O
// pedido vem assinado, e conta pelo meio de l.
func (s *Service) wired(l *link, w http.ResponseWriter, r *http.Request, path string) {
	inner := r.Clone(r.Context())
	inner.URL.Path = "/api/mesh/pairing" + path
	id := strings.Trim(strings.TrimSuffix(path, sealed.Suffix), "/")
	p, err := s.SignedLive(inner, id, nil)
	switch {
	case err != nil:
		s.RefuseEnded(w, inner, id, http.StatusUnauthorized)
		http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
		return
	case p.Mobile != l.peer.Phone || p.PeerFingerprint != l.peer.Fingerprint || !strings.EqualFold(r.Header.Get("Upgrade"), sealed.Upgrade):
		http.Error(w, "pedido inválido", http.StatusBadRequest)
		return
	case !s.accepts(r.Context(), p.ID, l):
		http.Error(w, "este computador não aceita a internet direta", http.StatusForbidden)
		return
	}
	if p.Mobile {
		s.phoneLink(l, p.ID)
	}
	stream, err := agentlink.SwitchTo(w, sealed.Upgrade)
	if err != nil {
		return
	}
	s.Behind.Carry(context.Background(), p, stream, l.medium())
}

// Called atende quem procurou este no pela malha (ver meet/via).
func (s *Service) Called(stream io.ReadWriteCloser, at netip.AddrPort) {
	s.defaults()
	s.finder.Called(stream, at)
}
