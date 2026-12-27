// Package sound guarda para onde vai o som deste computador: varias saidas dele e varios
// nos ao mesmo tempo. Quem o distribui e o agente, na sessao da pessoa.
package sound

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"time"
)

// key guarda a escolha em panel_config.
const key = "remote_control_sound"

const maxTargets = 16

var (
	// O nome vai parar a configuracao do servidor de som: so letras que la nao mandam nada.
	outputName = regexp.MustCompile(`^[A-Za-z0-9._:\-]{1,200}$`)
	nodeID     = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
)

// ErrInvalid: um destino com um nome que nao pode existir, repetido ou a mais.
var ErrInvalid = errors.New("escolha de saídas de som inválida")

// Group sao os destinos escolhidos; vao sempre inteiros.
type Group struct {
	// Enabled: a placa «Bindnet» e a saida deste computador.
	Enabled bool `json:"enabled"`
	// Turn muda cada vez que a pessoa liga ou desliga: so entao o agente mexe na saida do sistema.
	Turn int64 `json:"turn,omitempty"`
	// Outputs sao placas deste computador, pelo nome que o sistema lhes da.
	Outputs []string `json:"outputs"`
	// Nodes sao os emparelhamentos que tocam tambem.
	Nodes []string `json:"nodes"`
}

func (g Group) valid() bool {
	fits := func(list []string, name *regexp.Regexp) bool {
		seen := slices.Compact(slices.Sorted(slices.Values(list)))
		return len(list) <= maxTargets && len(seen) == len(list) && !slices.ContainsFunc(list, func(item string) bool { return !name.MatchString(item) })
	}
	return fits(g.Outputs, outputName) && fits(g.Nodes, nodeID)
}

// filled troca listas em falta por vazias: quem le recebe sempre listas.
func (g Group) filled() Group {
	if g.Outputs == nil {
		g.Outputs = []string{}
	}
	if g.Nodes == nil {
		g.Nodes = []string{}
	}
	return g
}

// Load le a escolha; sem ela, desligado e sem destinos.
func Load(ctx context.Context, db *sql.DB) (Group, error) {
	var text string
	err := db.QueryRowContext(ctx, `SELECT value FROM panel_config WHERE key = $1`, key).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) || err == nil && text == "" {
		return Group{}.filled(), nil
	}
	var group Group
	if err == nil {
		err = json.Unmarshal([]byte(text), &group)
	}
	return group.filled(), err
}

// Save valida e grava a escolha inteira. Sem turn, muda so os destinos: ligado e desligado ficam como estavam.
func Save(ctx context.Context, db *sql.DB, group Group, turn bool) (Group, error) {
	if !group.valid() {
		return Group{}, ErrInvalid
	}
	before, err := Load(ctx, db)
	if err != nil {
		return Group{}, err
	}
	if group.Turn = time.Now().UnixMilli(); !turn {
		group.Enabled, group.Turn = before.Enabled, before.Turn
	}
	group = group.filled()
	raw, err := json.Marshal(group)
	if err == nil {
		_, err = db.ExecContext(ctx, `INSERT INTO panel_config (key, value, updated_at) VALUES ($1, $2, CURRENT_TIMESTAMP)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = CURRENT_TIMESTAMP`, key, string(raw))
	}
	return group, err
}
