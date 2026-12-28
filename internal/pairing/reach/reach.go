// Package reach escolhe por que enderecos da rede local se chega a outro no:
// tenta-os ao mesmo tempo, com pouco tempo, e lembra-se por um bocado dos que
// nao responderam. So abre e fecha a ligacao: o pedido vai depois, a um de cada
// vez, para o outro no nunca ficar com pedidos a dobrar.
package reach

import (
	"context"
	"iter"
	"net"
	"net/url"
	"sync"
	"time"
)

const (
	// Wait e o tempo da rede local para responder: sobrevive a perda do primeiro pacote.
	Wait = 1300 * time.Millisecond
	// quarantine: um endereco que falhou fica este tempo para o fim da lista.
	quarantine = 30 * time.Second
	maxKnown   = 512
)

// Memory sao os canais que falharam ha pouco.
type Memory struct {
	mu     sync.Mutex
	missed map[string]time.Time
	worked map[string]time.Time
}

// warm: um canal que serviu ha tao pouco nao precisa de prova: a ligacao dele
// ainda esta aberta, e provar custava uma volta por pedido.
const warm = 30 * time.Second

// Worked lembra que o canal acabou de servir.
func (m *Memory) Worked(channel string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.worked == nil || len(m.worked) >= maxKnown {
		m.worked = map[string]time.Time{}
	}
	m.worked[channel] = time.Now()
}

// Warm diz se algum destes canais serviu ha pouco.
func (m *Memory) Warm(channels []string) bool {
	known, _ := m.warmFirst(channels)
	return known != ""
}

func (m *Memory) warmFirst(channels []string) (known string, rest []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, channel := range channels {
		if at, ok := m.worked[channel]; known == "" && ok && time.Since(at) < warm {
			known = channel
		} else {
			rest = append(rest, channel)
		}
	}
	return known, rest
}

// Forget esquece tudo: a rede deste computador mudou, e o que falhava pode ja
// servir, tal como o contrario.
func (m *Memory) Forget() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.missed, m.worked = nil, nil
}

// Miss lembra que o canal nao serviu.
func (m *Memory) Miss(channel string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.missed == nil || len(m.missed) >= maxKnown {
		m.missed = map[string]time.Time{}
	}
	m.missed[channel] = time.Now()
	delete(m.worked, channel)
}

// Split separa os canais a tentar ja dos que falharam ha pouco: esses so se
// tentam quando nada mais serviu.
func (m *Memory) Split(channels []string) (fresh, resting []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, channel := range channels {
		if at, ok := m.missed[channel]; ok && time.Since(at) < quarantine {
			resting = append(resting, channel)
		} else {
			fresh = append(fresh, channel)
		}
	}
	return fresh, resting
}

type answer struct {
	channel string
	ok      bool
}

// Open entrega os canais que aceitam ligacoes, o mais rapido primeiro. baseOf
// da o endereco HTTP de um canal ("" se for invalido).
func (m *Memory) Open(ctx context.Context, channels []string, baseOf func(string) string) iter.Seq[string] {
	return func(yield func(string) bool) {
		known, channels := m.warmFirst(channels)
		if known != "" && !yield(known) {
			return
		}
		probing, cancel := context.WithTimeout(ctx, Wait)
		defer cancel()
		answers, asked := make(chan answer, len(channels)), 0
		for _, channel := range channels {
			target, err := url.Parse(baseOf(channel))
			if err != nil || target.Host == "" {
				continue
			}
			asked++
			go func() {
				conn, err := Dial(probing, "tcp", hostPort(target))
				if err == nil {
					conn.Close()
				}
				answers <- answer{channel, err == nil}
			}()
		}
		for range asked {
			got := <-answers
			if !got.ok {
				// Quem desistiu nao fica a saber nada do canal.
				if ctx.Err() == nil {
					m.Miss(got.channel)
				}
				continue
			}
			if ctx.Err() != nil || !yield(got.channel) {
				return
			}
		}
	}
}

func hostPort(target *url.URL) string {
	port := target.Port()
	if port == "" {
		port = map[bool]string{true: "443", false: "80"}[target.Scheme == "https"]
	}
	return net.JoinHostPort(target.Hostname(), port)
}
