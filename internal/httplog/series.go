package httplog

import (
	"os"
	"time"
)

// seriesMinutes e quantos minutos o grafico de pedidos mostra.
const seriesMinutes = 40

// MinutePoint conta os pedidos de um minuto por tipo de resposta.
type MinutePoint struct {
	At           time.Time `json:"at"`
	Requests     int       `json:"requests"`
	Success      int       `json:"success"`
	Redirects    int       `json:"redirects"`
	ClientErrors int       `json:"clientErrors"`
	ServerErrors int       `json:"serverErrors"`
}

// Series conta os pedidos por minuto a partir do fim do log. complete e
// falso quando a parte lida do log nao chega ao inicio da janela.
func (s *Service) Series(now time.Time) (points []MinutePoint, complete bool, err error) {
	start := now.UTC().Truncate(time.Minute).Add(-(seriesMinutes - 1) * time.Minute)
	points = make([]MinutePoint, seriesMinutes)
	for i := range points {
		points[i].At = start.Add(time.Duration(i) * time.Minute)
	}
	file, err := os.Open(s.logPath())
	if os.IsNotExist(err) {
		return points, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, false, err
	}
	from := max(info.Size()-maxScanBytes, 0)
	complete = from == 0
	_, err = scanLines(file, from, info.Size(), func(r Request) {
		at, err := time.Parse(time.RFC3339, r.Time)
		if err != nil {
			return
		}
		if at.Before(start) {
			complete = true
			return
		}
		if i := int(at.Sub(start) / time.Minute); i < seriesMinutes {
			points[i].add(r.Status)
		}
	})
	return points, complete, err
}

func (p *MinutePoint) add(status int) {
	p.Requests++
	switch {
	case status >= 500:
		p.ServerErrors++
	case status >= 400:
		p.ClientErrors++
	case status >= 300:
		p.Redirects++
	default:
		p.Success++
	}
}
