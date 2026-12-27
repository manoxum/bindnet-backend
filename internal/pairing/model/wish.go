package model

const maxWishMinutes = 366 * 24 * 60

// Wish sao as sessoes que o celular quer assim que o emparelhamento valer. So informa
// quem decide aqui; nao da acesso a nada.
type Wish struct {
	// Control: usar o rato e o teclado deste computador, com imagem e som.
	Control bool `json:"control"`
	// Display: ser ecra externo deste computador.
	Display bool `json:"display"`
	// Allow: este computador tambem pode controlar o celular. Um app antigo nao o diz.
	Allow bool `json:"allow,omitempty"`
	// Minutes como nos acordos: 0 = enquanto durar o emparelhamento, -1 = uma sessao.
	Minutes int `json:"minutes"`
}

// Valid diz se ha algo a mostrar.
func (w *Wish) Valid() bool {
	return w != nil && (w.Control || w.Display || w.Allow) && w.Minutes >= -1 && w.Minutes <= maxWishMinutes
}
