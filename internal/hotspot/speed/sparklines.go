package speed

import (
	"sort"
	"strings"
	"time"
)

// Dez minutos em 30 pontos (20 s cada) chegam para um grafico do tamanho de
// uma palavra.
const (
	sparklineWindow = 10 * time.Minute
	sparklinePoints = 30
)

type sparklinePoint struct {
	DownloadBps float64 `json:"downloadBps"`
	UploadBps   float64 `json:"uploadBps"`
}

// deviceSparkline sao sparklinePoints medias seguidas, da mais antiga para
// agora; um intervalo sem amostras fica a zero.
type deviceSparkline struct {
	MAC    string           `json:"mac"`
	Points []sparklinePoint `json:"points"`
}

// sparklines resume a janela de todos os dispositivos com amostras nela. Uma
// so chamada evita pedir a serie de 1 s de cada linha da lista.
func (s *HistoryStore) sparklines(now time.Time) []deviceSparkline {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := now.Add(-sparklineWindow)
	step := sparklineWindow / sparklinePoints
	result := []deviceSparkline{}
	for mac, h := range s.history {
		first := sort.Search(len(h.samples), func(i int) bool { return h.samples[i].At.After(start) })
		if mac == GlobalKey || first == len(h.samples) {
			continue
		}
		result = append(result, deviceSparkline{MAC: mac, Points: averageSamples(h.samples[first:], start, step)})
	}
	sort.Slice(result, func(i, j int) bool { return strings.Compare(result[i].MAC, result[j].MAC) < 0 })
	return result
}

func averageSamples(samples []speedSample, start time.Time, step time.Duration) []sparklinePoint {
	points := make([]sparklinePoint, sparklinePoints)
	counts := make([]float64, sparklinePoints)
	for _, sample := range samples {
		i := min(int(sample.At.Sub(start)/step), sparklinePoints-1)
		points[i].DownloadBps += sample.DownloadBps
		points[i].UploadBps += sample.UploadBps
		counts[i]++
	}
	for i, count := range counts {
		if count > 0 {
			points[i].DownloadBps /= count
			points[i].UploadBps /= count
		}
	}
	return points
}
