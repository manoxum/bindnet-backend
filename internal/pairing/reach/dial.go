package reach

import (
	"context"
	"net"
	"time"
)

const (
	// calm e quanto o outro lado pode ficar sem confirmar o que se lhe enviou: passado
	// isto a ligacao fecha-se e o pedido segue por outro caminho. Sem este limite o
	// sistema insistia varios minutos por uma rede que ja nao existe.
	calm = 4 * time.Second
	// busy vale enquanto ha muito por entregar: quem recebe pode estar vivo e so parado
	// (um disco lento), e o limite do sistema nao distingue um caso do outro. Quem os
	// distingue entao e o guard.
	busy = 5 * time.Minute
	// roomy: o que cabe sempre em quem recebe. Abaixo disto ninguem fica parado por
	// falta de espaco.
	roomy = 32 << 10
)

// Dial abre a ligacao, na rede local ou ao servidor do gateway. Variavel so para os
// testes.
var Dial = Watched

// Watched abre uma ligacao que se fecha sozinha poucos segundos depois de o outro
// lado deixar de existir, esteja a enviar, a espera de resposta ou parada.
func Watched(ctx context.Context, network, address string) (net.Conn, error) {
	dialer := &net.Dialer{KeepAliveConfig: net.KeepAliveConfig{Enable: true, Idle: 4 * time.Second, Interval: 2 * time.Second, Count: 2}}
	conn, err := dialer.DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	return watch(conn), nil
}
