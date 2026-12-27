package remotecontrol

// Pedidos cruzados com um celular: ao emparelhar, cada lado quer uma coisa. Um nao
// apaga o outro, e cada pessoa so confirma a parte que ainda nao aceitou.

import (
	"time"

	"bindnet/backend/internal/pairing"
)

// StateCrossed: este no pediu um sentido e o celular pediu o contrario. Para as
// pessoas e um pedido recebido; aceite aqui, o celular confirma a parte dele.
const StateCrossed = "crossed"

// mine e o sentido que so este no pede a um celular: ele pede sempre o contrario.
func (k Kind) mine() string {
	if k == Display {
		return ModeReceive
	}
	return ModeSend
}

// cross junta o pedido do celular ao que este no ja tinha por responder; changed diz
// se ha algo novo a perguntar aqui. Fora destes casos, handled e falso.
func (g *Grant) cross(grantID string, terms Terms) (handled, changed bool) {
	switch {
	case g.State != StatePlanned && g.State != StatePendingOut && g.State != StateCrossed:
		return false, false
	case terms.Mode == ModeBoth:
		return false, false
	case g.Mode == ModeBoth:
		return true, false // a parte dele ja foi aceite aqui: falta ele confirmar o resto
	case g.Mode == terms.Mode:
		return false, false // querem o mesmo (ver meet)
	}
	wide := Terms{Mode: ModeBoth, Minutes: longer(g.Minutes, terms.Minutes), Screen: g.Screen || terms.Screen}
	g.ID, g.State, g.Terms, g.ExpiresAt, g.Notice, g.Enabled = grantID, StateCrossed, wide, nil, false, false
	return true, true
}

// longer: os dois confirmam o acordo final, e quem aceita ainda o pode encurtar.
func longer(a, b int) int {
	if a == 0 || b == 0 {
		return 0
	}
	return max(a, b)
}

// acceptCrossed: se so ficou o que o celular pediu, vale ja; senao falta ele confirmar.
func (g *Grant) acceptCrossed(kind Kind, terms Terms, now time.Time) {
	if terms.Mode == (Terms{Mode: kind.mine()}).reversed().Mode {
		g.activate(terms, "left", now)
		g.ViewOnly = false
		return
	}
	g.ID, g.State, g.Terms = newGrantID(), StatePendingOut, terms
}

// refuseCrossed tira so o que o celular pediu: o pedido daqui continua de pe.
func (g *Grant) refuseCrossed(kind Kind) {
	g.ID, g.State, g.Mode = newGrantID(), StatePendingOut, kind.mine()
}

// waits diz se o emparelhamento ainda nao vale mas vai a caminho: o pedido fica planeado.
func waits(p pairing.Pairing) bool {
	return p.State == pairing.StatePendingOut || p.State == pairing.StateConfirming
}
