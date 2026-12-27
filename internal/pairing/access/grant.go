package access

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/relay"
	"bindnet/backend/internal/pairing/signing"
	"bindnet/backend/internal/pairing/store"
)

// Lado do intermediario (B): um par (A) pede, com o seu token, que este no
// chegue a um servico de outro (C).

// Grant e um repasse autorizado: serve Host a favor de Link.To.
type Grant struct {
	relay.Link
	Host   string
	medium string
}

// Medium e o meio por onde o pedido entrou neste no.
func (g Grant) Medium() string { return g.medium }

// Refusal e a recusa de um repasse, com o estado HTTP a devolver.
type Refusal struct {
	Status  int
	Message string
}

func (r *Refusal) Error() string { return r.Message }

var (
	errRelayDenied = &Refusal{http.StatusForbidden, "este Bindnet não repassa esse serviço a quem o pede"}
	errRelayLoop   = &Refusal{http.StatusLoopDetected, "o pedido já passou por outro intermediário"}
)

// Repass decide se o pedido pode seguir para o dono do servico.
func (s *Gate) Repass(ctx context.Context, r *http.Request) (Grant, error) {
	if relayOrigin(r) != "" {
		return Grant{}, errRelayLoop
	}
	token := strings.TrimSpace(r.Header.Get(signing.HeaderToken))
	id, _, ok := strings.Cut(token, ".")
	owner := strings.TrimSpace(r.Header.Get(signing.HeaderRelayTo))
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(r.Header.Get(headerRequestedHost)), "."))
	if !ok || !protocol.UUIDPattern.MatchString(id) || !protocol.FingerprintPattern.MatchString(owner) {
		return Grant{}, errRelayDenied
	}
	medium := s.mediumFor(ctx, r, token)
	key, version := token+"|"+owner+"|"+host+"|"+medium, s.Auth.Version()
	if grant, ok := s.grants.get(key, version, time.Now()); ok {
		return grant, nil
	}
	p, err := store.Get(ctx, s.DB, id)
	if err != nil || !p.Live(time.Now()) || !holdsToken(p, token) {
		return Grant{}, errRelayDenied
	}
	grant := Grant{Host: host, medium: medium}
	grant.PairingID, grant.OwnerFingerprint = p.ID, owner
	me, err := s.Identity(ctx)
	if err != nil || owner == me.Fingerprint || owner == p.PeerFingerprint {
		return Grant{}, errRelayLoop
	}
	if grant, err = s.Renew(ctx, grant); err == nil {
		s.grants.put(key, grant, version, grant.Until(time.Now().Add(grantTTL)))
	}
	return grant, err
}

// Renew volta a conferir um repasse ja autorizado; e o que corta uma ligacao
// aberta quando o dono, este no ou a validade lhe poem fim.
func (s *Gate) Renew(ctx context.Context, grant Grant) (Grant, error) {
	link, ok, err := s.Relay.Find(ctx, grant.PairingID, grant.Host, grant.OwnerFingerprint)
	if err != nil {
		return Grant{}, err
	}
	if !ok || !s.accepts(ctx, grant.PairingID, grant.medium) {
		return Grant{}, errRelayDenied
	}
	grant.Link = link
	return grant, nil
}

// grantTTL limita quanto tempo vale uma autorizacao sem voltar a base. Uma
// validade que acabe antes encurta-a, e uma mudanca (retirar, revogar) muda a versao e
// invalida logo todas.
const grantTTL = 5 * time.Second

type cachedGrant struct {
	grant   Grant
	version uint64
	until   time.Time
}

type grantCache struct {
	mu      sync.Mutex
	entries map[string]cachedGrant
}

func (c *grantCache) get(key string, version uint64, now time.Time) (Grant, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	return entry.grant, ok && entry.version == version && now.Before(entry.until)
}

func (c *grantCache) put(key string, grant Grant, version uint64, until time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil || len(c.entries) > 1024 {
		c.entries = map[string]cachedGrant{}
	}
	c.entries[key] = cachedGrant{grant: grant, version: version, until: until}
}
