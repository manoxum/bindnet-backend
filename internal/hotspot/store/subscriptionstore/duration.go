package subscriptionstore

import "time"

// maxPerUnit trava prazos absurdos (cerca de dez anos em qualquer unidade).
var maxPerUnit = map[string]int{"hour": 87600, "day": 3650, "week": 520, "month": 120}

// Duration e o prazo comprado; Value nil = sem prazo.
type Duration struct {
	Value *int
	Unit  string
}

func (d Duration) Valid() bool {
	limit, known := maxPerUnit[d.Unit]
	return known && (d.Value == nil || (*d.Value > 0 && *d.Value <= limit))
}

// add soma o prazo a from, em UTC. Num mes mais curto fica no ultimo dia, e
// anchorDay lembra o dia de partida: quem renova todos os meses desde 31/01
// passa por 28/02 e volta a 31/03, sem perder dias a cada renovacao.
func (d Duration) add(from time.Time, anchorDay int) (time.Time, int) {
	from = from.UTC()
	switch d.Unit {
	case "hour":
		from = from.Add(time.Duration(*d.Value) * time.Hour)
	case "week":
		from = from.AddDate(0, 0, 7**d.Value)
	case "month":
		anchorDay = max(anchorDay, from.Day())
		first := time.Date(from.Year(), from.Month()+time.Month(*d.Value), 1, from.Hour(), from.Minute(), from.Second(), from.Nanosecond(), time.UTC)
		last := first.AddDate(0, 1, -1).Day()
		return first.AddDate(0, 0, min(anchorDay, last)-1), anchorDay
	default:
		from = from.AddDate(0, 0, *d.Value)
	}
	return from, from.Day()
}
