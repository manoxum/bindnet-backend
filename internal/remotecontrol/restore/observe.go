package restore

// O que o agente conta e a pergunta a cada no a espera: esta perto? Se sim, repoe-se.

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing"
)

// Observe le o estado do agente sem o fazer esperar pela rede.
func (v *Visitor) Observe(status json.RawMessage) {
	var seen struct {
		Nodes map[string]struct {
			AwaitingPin bool `json:"awaitingPin"`
		} `json:"nodes"`
	}
	if v == nil || json.Unmarshal(status, &seen) != nil {
		return
	}
	var due []string
	v.mu.Lock()
	v.seen = v.now()
	for id := range v.nodes {
		if !seen.Nodes[id].AwaitingPin {
			delete(v.nodes, id)
		}
	}
	for id, node := range seen.Nodes {
		if !node.AwaitingPin {
			continue
		}
		entry := v.nodes[id]
		if entry == nil {
			entry = &waitingNode{}
			v.nodes[id] = entry
		}
		if !entry.asking && !entry.dismissed && entry.state != stateApproved && v.now().Sub(entry.asked) >= askAgain {
			entry.asking, entry.asked = true, v.now()
			due = append(due, id)
		}
	}
	v.mu.Unlock()
	for _, id := range due {
		v.spawn(func() { v.probe(id) })
	}
}

// probe pergunta sem prova nenhuma; a pergunta pode repetir-se.
func (v *Visitor) probe(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var got reply
	var name string
	on, err := v.on(ctx, id)
	if err == nil && on {
		var p pairing.Pairing
		if p, err = v.find(ctx, id); err == nil && !p.Mobile {
			name = p.PeerName
			err = v.peers.CallPeer(pairing.Repeatable(ctx), p, http.MethodPost, "/"+p.ID+"/restore", request{PublicAddress: v.address(ctx)}, &got)
		}
	}
	v.mu.Lock()
	entry := v.nodes[id]
	if entry == nil {
		v.mu.Unlock()
		return
	}
	// Um Bindnet antigo responde 404: nunca se mostra nem se repoe.
	entry.asking, entry.name, entry.state = false, name, got.State
	if err != nil {
		entry.state = ""
	}
	// Perto, com ou sem PIN definido: repoe-se sozinho. Com o PIN bloqueado por tentativas, nao.
	near := entry.state == stateReady || entry.state == stateNoSecret
	if near {
		v.approve(id)
	}
	v.mu.Unlock()
	if near {
		v.wake()
		// Um Bindnet antigo do outro lado ignora o campo: fica sem o aviso.
		if p, err := v.find(ctx, id); err == nil {
			_ = v.peers.CallPeer(pairing.Repeatable(ctx), p, http.MethodPost, "/"+p.ID+"/restore", request{PublicAddress: v.address(ctx), Restored: true}, &reply{})
		}
		v.peers.Notify("Sessão reposta", name+" voltou a ficar perto: reabre-se o que estava aberto.", false)
	}
}
