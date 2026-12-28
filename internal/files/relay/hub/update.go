package hub

import "time"

// watchEvery: intervalo minimo entre pedidos para voltar a percorrer a pasta.
const watchEvery = 4 * time.Second

// Update troca a lista de ficheiros de uma partilha. So a aba dona o pode
// fazer; o id e o link mantem-se. Uma pasta pode ficar vazia.
func (h *Hub) Update(clientID, shareID string, entries []Entry) (*Share, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.shares[shareID]
	if s == nil {
		return nil, ErrGone
	}
	if s.ClientID != clientID {
		return nil, ErrClaimed
	}
	clean, total, err := cleanEntries(s.Kind, entries, true)
	if err != nil {
		return nil, err
	}
	if !sameEntries(s.Entries, clean) {
		// Nunca alterar o slice antigo: ha descargas a percorre-lo.
		s.Entries, s.SizeBytes, s.Items = clean, total, len(clean)
		s.Rev = max(time.Now().UnixMilli(), s.Rev+1)
	}
	cp := h.snapshotLocked(s)
	return &cp, nil
}

func sameEntries(a, b []Entry) bool {
	if len(a) != len(b) {
		return false
	}
	known := make(map[Entry]bool, len(a))
	for _, e := range a {
		known[e] = true
	}
	for _, e := range b {
		if !known[e] {
			return false
		}
	}
	return true
}

// Watch pede a aba dona que volte a percorrer a partilha, porque alguem a esta
// a ver. Sem ninguem a ver nao ha pedidos, por isso a aba nao precisa de sondar.
func (h *Hub) Watch(shareID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.shares[shareID]
	if s == nil || time.Since(s.asked) < watchEvery {
		return
	}
	c := h.clients[s.ClientID]
	if c == nil || c.ch == nil {
		return
	}
	select {
	case c.ch <- Event{Type: "rescan", Share: shareID}:
		s.asked = time.Now()
	default:
	}
}
