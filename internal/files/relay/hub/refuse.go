package hub

// Refuse: a aba dona diz que nao consegue responder a um pedido. A descarga
// falha ja, em vez de esperar; com release a partilha fica offline ate uma aba
// a retomar. Devolve false se o pedido nao vem da dona.
func (h *Hub) Refuse(clientID, shareID, transferID string, release bool) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.shares[shareID]
	if s == nil || s.ClientID != clientID {
		return false
	}
	if release {
		s.released = true
	}
	if t := h.transfers[transferID]; t != nil && t.shareID == shareID {
		t.cancel()
	}
	return true
}

// drop fecha o canal de eventos da aba dona de uma partilha que nao respondeu.
// Uma aba viva volta a ligar-se sozinha; ate la a partilha esta offline.
func (h *Hub) drop(shareID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := h.shares[shareID]
	if s == nil {
		return
	}
	if c := h.clients[s.ClientID]; c != nil && c.ch != nil {
		close(c.ch)
		c.ch = nil
	}
}
