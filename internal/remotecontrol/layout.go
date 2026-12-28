package remotecontrol

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"bindnet/backend/internal/pairing"
)

// maxCell limita a grelha a volta deste computador.
const maxCell = 100

// maxSpan e a maior largura ou altura de um ladrilho.
const maxSpan = 5

// Limites da velocidade do ponteiro, em percentagem.
const minSpeed, maxSpeed = 25, 400

// Layout e o que quem controla muda quando quiser, sem perguntar ao outro.
// X e Y sao a celula do no na grelha, com este computador em (0,0); (0,0) no no
// quer dizer «sem celula». Side e Position derivam dela (e servem os programas
// que ainda so conhecem a borda).
type Layout struct {
	Enabled   bool   `json:"enabled"`
	Side      string `json:"side"`
	Position  int    `json:"position"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
	Clipboard bool   `json:"clipboard"`
	// ClipboardFiles: copiar e colar ficheiros, a parte do texto; ausente = desligado.
	ClipboardFiles bool `json:"clipboardFiles"`
	// W e H sao as celulas que o ladrilho ocupa para a direita e para baixo de
	// X,Y (0 = 1): entra-se nele a partir de qualquer ecra ao lado delas.
	W int `json:"w"`
	H int `json:"h"`
	// Screens poe cada ecra do no na sua celula (nome do monitor); vazio = juntos
	// em X,Y. Ausente num pedido = fica como esta.
	Screens   Screens `json:"screens,omitempty"`
	ADBSerial string  `json:"adbSerial"`
	// PointerSpeed: percentagem aplicada ao movimento; 0 = automática (ver o agente).
	PointerSpeed int `json:"pointerSpeed"`
}

var serialPattern = regexp.MustCompile(`^[A-Za-z0-9._:\-]{0,128}$`)

var steps = map[string][2]int{"left": {-1, 0}, "right": {1, 0}, "top": {0, -1}, "bottom": {0, 1}}

func abs(v int) int { return max(v, -v) }

func (l Layout) validate() error {
	switch {
	case l.Side != "" && steps[l.Side] == [2]int{}:
		return errors.New("borda inválida")
	case l.Position < 0 || l.Position > maxCell || abs(l.X) > maxCell || abs(l.Y) > maxCell:
		return errors.New("posição inválida")
	case l.W < 0 || l.W > maxSpan || l.H < 0 || l.H > maxSpan:
		return errors.New("tamanho do ladrilho inválido")
	case !l.Screens.valid():
		return errors.New("disposição dos ecrãs inválida")
	case validSpeed(l.PointerSpeed) != nil:
		return validSpeed(l.PointerSpeed)
	// Vai para a linha de comandos do adb: nunca pode parecer uma opcao.
	case !serialPattern.MatchString(l.ADBSerial) || strings.HasPrefix(l.ADBSerial, "-"):
		return errors.New("dispositivo adb inválido")
	}
	return nil
}

func (l Layout) placed() bool { return l.X != 0 || l.Y != 0 }

// over junta o pedido ao que esta gravado. Quem nao manda celula e nao muda de
// borda mantem a que tinha.
func (l Layout) over(stored Layout) Layout {
	// Um programa que nao conhece o tamanho nao o desfaz se nao mudar de sitio.
	if l.W == 0 && l.H == 0 && (!l.placed() || l.X == stored.X && l.Y == stored.Y) {
		l.W, l.H = stored.W, stored.H
	}
	if !l.placed() {
		if l.Side == stored.Side && l.Position == stored.Position {
			l.X, l.Y = stored.X, stored.Y
		}
		return l
	}
	switch {
	case abs(l.X) >= abs(l.Y) && l.X < 0:
		l.Side = "left"
	case abs(l.X) >= abs(l.Y):
		l.Side = "right"
	case l.Y < 0:
		l.Side = "top"
	default:
		l.Side = "bottom"
	}
	l.Position = max(abs(l.X), abs(l.Y)) - 1
	return l
}

func pointers[T any](list []T, node func(*T) *Node) []*Node {
	out := make([]*Node, len(list))
	for i := range list {
		out[i] = node(&list[i])
	}
	return out
}

// fill da uma celula livre, em fila a partir da borda, a quem so tem borda.
func fill(nodes []*Node) {
	taken, loose := map[[2]int]bool{}, []*Node{}
	for _, n := range nodes {
		switch {
		// Sem sessao, o no continua a guardar a sua celula.
		case n.placed():
			for x := range max(n.W, 1) {
				for y := range max(n.H, 1) {
					taken[[2]int{n.X + x, n.Y + y}] = true
				}
			}
		case n.State == StateActive && steps[n.Side] != [2]int{}:
			loose = append(loose, n)
		}
	}
	slices.SortFunc(loose, func(a, b *Node) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	for _, n := range loose {
		step := steps[n.Side]
		for k := 1; k <= maxCell; k++ {
			if cell := [2]int{step[0] * k, step[1] * k}; !taken[cell] {
				taken[cell], n.X, n.Y = true, cell[0], cell[1]
				break
			}
		}
	}
}

// SetLayout liga, desliga e posiciona: decide so quem controla.
func (s *Service) SetLayout(ctx context.Context, id string, layout Layout) (Node, error) {
	if err := layout.validate(); err != nil {
		return Node{}, err
	}
	var owner pairing.Pairing
	stopped := false
	node, err := s.update(ctx, id, func(p pairing.Pairing, g *Grant) error {
		if layout.Enabled && (newNode(p, *g, time.Now()).State != StateActive || g.Mode == ModeReceive) {
			return errors.New("não há emparelhamento de controle válido para controlar este nó")
		}
		if layout.Screens == nil {
			layout.Screens = g.Screens
		}
		owner, stopped = p, g.StartedAt != nil && g.Enabled && !layout.Enabled
		g.Layout = layout.over(g.Layout)
		return nil
	})
	if err == nil && stopped {
		// Parar o controle acaba a sessao: se era so uma, o acordo acaba com ela.
		return s.endOnce(ctx, owner)
	}
	return node, err
}
