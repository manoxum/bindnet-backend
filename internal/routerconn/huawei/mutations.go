// mutations.go reúne as operações que mudam o router: sempre MAC/IP já
// validados por routerconn, sempre dentro de uma sessão (connector.run),
// nunca texto do operador interpolado livre num comando.
package huawei

import (
	"context"
	"errors"
	"strings"

	"bindnet/backend/internal/routerconn"
)

// ErrCommandFailed: o router recusou o comando (resposta com errorMarker).
var ErrCommandFailed = errors.New("o router recusou o comando")

// SetMacFilterEntry acrescenta ou retira um MAC da lista do filtro - não
// muda o modo (desligado/permitidos/bloqueados), só a lista.
func (c Connector) SetMacFilterEntry(ctx context.Context, mac string, allow bool) error {
	clean, err := routerconn.ValidateMAC(mac)
	if err != nil {
		return err
	}
	command := cmdDelWifiFilter + clean
	if allow {
		command = cmdAddWifiFilter + clean
	}
	return c.run(ctx, func(ctx context.Context, session *routerconn.Session) error {
		return runAndCheck(ctx, session, command)
	})
}

// EnableAllowListMode só liga o modo "só os permitidos entram" se as
// entradas atuais do router baterem exatamente com expectedCurrentEntries -
// o painel tem de mostrar essa lista ao operador antes de pedir isto.
// Protege contra o caso já visto: entradas antigas no filtro, alguém a
// ficar de fora sem se dar conta.
func (c Connector) EnableAllowListMode(ctx context.Context, expectedCurrentEntries []string) error {
	return c.run(ctx, func(ctx context.Context, session *routerconn.Session) error {
		text, err := runCommand(ctx, session, cmdShowMacFilter)
		if err != nil {
			return err
		}
		current := parseFilterState(text)
		if !sameEntries(current.Entries, expectedCurrentEntries) {
			return errors.New("as entradas do filtro mudaram desde a última leitura; reveja antes de ligar")
		}
		return runAndCheck(ctx, session, cmdEnableFilter)
	})
}

// SetFirewallBlock corta ou repõe a saída de um aparelho pelo IP (igual em
// espírito ao bloqueio "traffic" do hotspot por cabo: sem MAC fiável no
// firewall deste firmware, o IP tem de estar reservado no DHCP do router).
func (c Connector) SetFirewallBlock(ctx context.Context, ip string, block bool) error {
	clean, err := routerconn.ValidateIP(ip)
	if err != nil {
		return err
	}
	command := cmdFirewallDelete + clean
	if block {
		command = cmdFirewallAdd + clean
	}
	return c.run(ctx, func(ctx context.Context, session *routerconn.Session) error {
		return runAndCheck(ctx, session, command)
	})
}

func runAndCheck(ctx context.Context, session *routerconn.Session, command string) error {
	text, err := runCommand(ctx, session, command)
	if err != nil {
		return err
	}
	if strings.Contains(text, errorMarker) {
		return ErrCommandFailed
	}
	return nil
}

func sameEntries(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	index := map[string]bool{}
	for _, entry := range got {
		index[entry] = true
	}
	for _, entry := range want {
		if !index[entry] {
			return false
		}
	}
	return true
}
