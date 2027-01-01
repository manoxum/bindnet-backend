package byid

import (
	"errors"
	"fmt"
	"log"
	"net/netip"

	"bindnet/backend/internal/pairing/path"
	"bindnet/backend/internal/pairing/punch"
)

// step e ate onde uma procura chegou; so avanca.
type step int

const (
	starting step = iota
	unannounced
	trying
	silent
	sameHouse
	otherPort
	oneWay
	across
	punched
	refused
)

var steps = map[step]string{
	starting:    "a publicar o pedido na rede pública",
	unannounced: "o outro ainda não se anunciou: confirme o ID e que lá estão ligados a «Internet direta» e «Encontrar pelo ID pela internet»",
	trying:      "há endereços anunciados para esse ID; a tentar ligar",
	silent:      "o outro anunciou-se há menos de meia hora, mas não respondeu: pode ter sido desligado, ou uma das redes não deixa ligar diretamente",
	sameHouse:   "o outro sai para a internet pelo mesmo endereço público que este: se estão na mesma rede, use o IP local dele, por exemplo 192.168.1.20:8531",
	otherPort:   "o outro lado responde por outra porta a cada destino (NAT simétrico) e a ligação ainda não fechou",
	oneWay:      "encontrado, mas a rede não deixa ligar diretamente: as mensagens só passam num sentido",
	across:      "outro Bindnet da malha conhece esse ID; a ligar",
	punched:     "encontrado e ligado; a confirmar o ID",
	refused:     "houve ligação, mas a apresentação foi recusada",
}

// reach avanca a procura e di-lo a quem a pediu.
func (f *Finder) reach(s *search, to step) {
	if s == nil {
		return
	}
	note(path.From(s.ctx), to)
	f.mu.Lock()
	further := to > s.step
	if further {
		s.step = to
	}
	f.mu.Unlock()
	if further {
		trace("procura: %s", steps[to])
		s.say(to)
	}
}

// note passa um passo ao resumo que os dois lados veem (ver path).
func note(l *path.Log, to step) {
	switch to {
	case unannounced:
		l.End(path.Public, path.Absent)
	case trying:
		l.Begin(path.P2P)
	case across:
		l.End(path.Mesh, path.Found)
	case silent:
		l.End(path.P2P, path.Silent)
	case sameHouse:
		l.End(path.P2P, path.SameNetwork)
	case otherPort:
		l.End(path.P2P, path.OtherPort)
	case oneWay:
		l.End(path.P2P, path.OneWay)
	}
}

// failed classifica um furo que expirou.
func failed(err error) (step, string) {
	switch {
	case errors.Is(err, punch.ErrOneWay):
		return oneWay, "chegaram batidas de lá, sem fechar"
	case errors.Is(err, punch.ErrOtherPort):
		return otherPort, "respondeu por outra porta, sem fechar"
	}
	return silent, "nada chegou de lá"
}

// trace escreve no diario sem dados pessoais: nem ID, nem nomes, nem o IP inteiro.
func trace(format string, values ...any) {
	log.Printf("[backend] pelo ID: "+format, values...)
}

// masked e o endereco so com os dois primeiros octetos.
func masked(at netip.AddrPort) string {
	if !at.Addr().Is4() {
		return "?"
	}
	ip := at.Addr().As4()
	return fmt.Sprintf("%d.%d.x.x:%d", ip[0], ip[1], at.Port())
}

// changes evita repetir a mesma linha de 10 em 10 segundos.
type changes struct{ last map[string]string }

func (c *changes) trace(topic, format string, values ...any) {
	line := fmt.Sprintf(format, values...)
	if c.fresh(topic, line) {
		trace("%s", line)
	}
}

// on regista a linha so quando key muda, ainda que os numeros dela variem.
func (c *changes) on(key, format string, values ...any) {
	if c.fresh("anuncio", key) {
		trace(format, values...)
	}
}

func (c *changes) fresh(topic, value string) bool {
	if c.last == nil {
		c.last = map[string]string{}
	}
	if c.last[topic] == value {
		return false
	}
	c.last[topic] = value
	return true
}
