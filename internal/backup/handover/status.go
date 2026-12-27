// Package handover entrega as copias de seguranca a uma aplicacao integrada
// (KaxaFirme), que as guarda, agenda e apaga. O Bindnet cifra sempre antes de
// entregar; a aplicacao nunca recebe a frase-passe nem dados legiveis.
package handover

import "time"

const (
	// Grace: sem uma copia guardada durante este tempo, o Bindnet volta a
	// fazer as suas.
	Grace = 48 * time.Hour
	// nextRunGrace e a folga depois da proxima copia anunciada, para uma regra
	// semanal nao parecer parada ao fim de dois dias.
	nextRunGrace = 24 * time.Hour
	// maxWait limita o que a aplicacao pode anunciar.
	maxWait = 35 * 24 * time.Hour
)

// Copy e uma copia entregue e o que a aplicacao confirmou.
type Copy struct {
	ID           string     `json:"id"`
	CreatedAt    time.Time  `json:"createdAt"`
	FinishedAt   *time.Time `json:"finishedAt"`
	Status       string     `json:"status"`
	SizeBytes    int64      `json:"sizeBytes"`
	Destinations int        `json:"destinations"`
	NextRunAt    *time.Time `json:"nextRunAt"`
}

// Status diz ao painel quem faz as copias.
type Status struct {
	// Allowed: ha uma aplicacao com permissao de copia.
	Allowed bool   `json:"allowed"`
	AppName string `json:"appName"`
	// Active: a aplicacao fez uma copia dentro do prazo e o agendamento do
	// Bindnet esta suspenso.
	Active bool `json:"active"`
	// Overdue: passou o prazo sem uma copia guardada.
	Overdue           bool       `json:"overdue"`
	Deadline          *time.Time `json:"deadline"`
	Last              *Copy      `json:"last"`
	LastStored        *Copy      `json:"lastStored"`
	PassphrasePending bool       `json:"passphrasePending"`
}

// storedUntil e o instante ate ao qual a ultima copia guardada chega.
func storedUntil(stored Copy) time.Time {
	from := stored.CreatedAt
	if stored.FinishedAt != nil {
		from = *stored.FinishedAt
	}
	until := from.Add(Grace)
	if stored.NextRunAt != nil {
		if next := stored.NextRunAt.Add(nextRunGrace); next.After(until) {
			until = next
		}
	}
	if limit := from.Add(maxWait); until.After(limit) {
		return limit
	}
	return until
}

// evaluate decide quem faz as copias. Sem nenhuma copia guardada o Bindnet
// continua com as suas: dar a permissao nao chega para as suspender.
func evaluate(allowedAt *time.Time, last, stored *Copy, now time.Time) Status {
	status := Status{Last: last, LastStored: stored}
	if allowedAt == nil {
		return status
	}
	status.Allowed = true
	deadline := allowedAt.Add(Grace)
	if stored != nil {
		until := storedUntil(*stored)
		status.Active = now.Before(until)
		if until.After(deadline) || status.Active {
			deadline = until
		}
	}
	status.Deadline = &deadline
	status.Overdue = !status.Active && !now.Before(deadline)
	return status
}
