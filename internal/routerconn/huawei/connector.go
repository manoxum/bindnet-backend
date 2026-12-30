package huawei

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"bindnet/backend/internal/routerconn"
)

// sessionTimeout: tempo máximo para uma operação inteira (ligar, entrar,
// correr os comandos). Generoso porque inclui o login, mas sempre com fim.
const sessionTimeout = 15 * time.Second

// credentialsSource é só o que o Connector precisa de routerconn.Store -
// uma interface própria para os ensaios poderem substituir a base de dados
// por credenciais fixas, sem abrir uma ligação real.
type credentialsSource interface {
	Get(ctx context.Context) (routerconn.Credentials, bool, error)
}

// Connector fala com um router Huawei concreto, sempre com uma sessão de
// cada vez (routerconn.WithSession) e só com os comandos fechados abaixo.
type Connector struct {
	Store credentialsSource
}

// ErrNotConfigured: ainda não há router guardado (painel, fase a implementar depois).
var ErrNotConfigured = errors.New("o router ainda não foi configurado")

func (c Connector) run(ctx context.Context, fn func(context.Context, *routerconn.Session) error) error {
	creds, ok, err := c.Store.Get(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotConfigured
	}
	return routerconn.WithSession(ctx, func(ctx context.Context) error {
		opCtx, cancel := context.WithTimeout(ctx, sessionTimeout)
		defer cancel()
		session, err := routerconn.Dial(opCtx, creds.Host, creds.Port)
		if err != nil {
			return redactErr(fmt.Errorf("ligação ao router: %w", err), creds.Password)
		}
		defer session.Close()
		if err := login(opCtx, session, creds); err != nil {
			return redactErr(err, creds.Password)
		}
		return redactErr(fn(opCtx, session), creds.Password)
	})
}

// ListClients junta os aparelhos por cabo (DHCP) e por Wi-Fi (associação).
func (c Connector) ListClients(ctx context.Context) ([]Client, error) {
	var clients []Client
	err := c.run(ctx, func(ctx context.Context, session *routerconn.Session) error {
		dhcpText, err := runCommand(ctx, session, cmdListDHCPUsers)
		if err != nil {
			return err
		}
		wifiText, err := runCommand(ctx, session, cmdListWifiAssoc)
		if err != nil {
			return err
		}
		clients = mergeClients(parseDHCPUsers(dhcpText), parseWifiAssoc(wifiText))
		return nil
	})
	return clients, err
}

// ListMacFilter devolve o modo e as entradas atuais do filtro por MAC.
func (c Connector) ListMacFilter(ctx context.Context) (FilterState, error) {
	var state FilterState
	err := c.run(ctx, func(ctx context.Context, session *routerconn.Session) error {
		text, err := runCommand(ctx, session, cmdShowMacFilter)
		if err != nil {
			return err
		}
		state = parseFilterState(text)
		return nil
	})
	return state, err
}

func runCommand(ctx context.Context, session *routerconn.Session, command string) (string, error) {
	if err := session.WriteLine(ctx, command); err != nil {
		return "", err
	}
	return session.ReadUntil(ctx, promptMarker)
}

// redactErr garante que a senha nunca sobrevive num erro devolvido por este pacote.
func redactErr(err error, password string) error {
	if err == nil || password == "" {
		return err
	}
	return errors.New(strings.ReplaceAll(err.Error(), password, "***"))
}
