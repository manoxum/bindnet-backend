package node

import (
	"sync"
	"time"
)

// authCacheTTL: validade de cada decisao de autorizacao.
const authCacheTTL = 10 * time.Second

type authEntry struct {
	allowed bool
	until   time.Time
}

type AuthCache struct {
	mu      sync.Mutex
	entries map[string]authEntry
	version uint64
}

func NewAuthCache() AuthCache { return AuthCache{entries: map[string]authEntry{}} }

func (c *AuthCache) Get(key string, now time.Time) (bool, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok || now.After(entry.until) {
		return false, false
	}
	return entry.allowed, true
}

// Version muda a cada Clear.
func (c *AuthCache) Version() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.version
}

// Put guarda uma decisao tomada na versao dada. Se entretanto algo mudou, a
// decisao leu dados velhos e nao pode sobreviver a revogacao.
func (c *AuthCache) Put(key string, allowed bool, now time.Time, version uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if version != c.version {
		return
	}
	if len(c.entries) > 4096 {
		c.entries = map[string]authEntry{}
	}
	c.entries[key] = authEntry{allowed: allowed, until: now.Add(authCacheTTL)}
}

func (c *AuthCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.version++
	c.entries = map[string]authEntry{}
}
