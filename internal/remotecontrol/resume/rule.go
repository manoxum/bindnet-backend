// Package resume decide quando uma sessao volta sem perguntar. A regra e a mesma no
// agente e no celular: os casos de testdata/vectors.json valem para os tres.
package resume

import (
	"errors"
	"slices"
	"time"
)

// Policy e a escolha deste computador para um no.
type Policy struct {
	// ResumeMinutes: ate que falha se retoma sem perguntar (0 = nunca).
	ResumeMinutes int `json:"resumeMinutes"`
	// ReaskHours: de quantas em quantas horas se volta a perguntar (0 = nunca).
	ReaskHours int `json:"reaskHours"`
}

// Default vale para quem nunca escolheu.
var Default = Policy{ResumeMinutes: 2}

// maxReaskHours sao trinta dias.
const maxReaskHours = 720

var errPolicy = errors.New("escolha nunca, 2 ou 15 minutos, e no máximo 720 horas")

func (p Policy) validate() error {
	if !slices.Contains([]int{0, 2, 15}, p.ResumeMinutes) || p.ReaskHours < 0 || p.ReaskHours > maxReaskHours {
		return errPolicy
	}
	return nil
}

// Moment e o que se sabe de uma sessao autorizada quando se quer retomar.
type Moment struct {
	Gap       time.Duration // tempo sem ligacao (zero: nunca caiu)
	SameAsker bool          // quem pede e o mesmo que ja estava (boot igual)
	Restarted bool          // os servicos deste computador pararam entretanto
	Age       time.Duration // desde a autorizacao
}

// Resume diz se a sessao volta sem perguntar. Na duvida, pergunta-se.
func (p Policy) Resume(m Moment) bool {
	switch {
	case m.Restarted || !m.SameAsker || m.Gap < 0 || m.Age < 0:
		return false
	case p.ReaskHours > 0 && m.Age >= time.Duration(p.ReaskHours)*time.Hour:
		return false
	}
	return m.Gap <= time.Duration(p.ResumeMinutes)*time.Minute
}
