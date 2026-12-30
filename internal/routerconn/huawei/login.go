// Package huawei fala com o router Huawei por Telnet, só com os comandos
// fechados abaixo - nunca um shell livre. A sintaxe exata (prompts,
// cabeçalhos das tabelas) foi vista na sessão partilhada por `screen`
// (ver WORKSTATE.md) mas ainda não confirmada campo a campo contra uma
// captura completa; antes de ligar isto a um router real, reconfirme os
// marcadores abaixo com uma sessão nova.
package huawei

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"bindnet/backend/internal/routerconn"
)

// promptMarker é o fim de linha de comando do firmware depois de autenticado.
const promptMarker = ">"

const (
	usernamePrompt = "Username:"
	passwordPrompt = "Password:"
	loginFailed    = "Error: Bad username or password"
)

// ErrAuth: o router recusou o utilizador/senha guardados.
var ErrAuth = errors.New("o router recusou o utilizador ou a senha guardados")

// login autentica numa sessão Telnet já aberta. Erros devolvidos nunca
// contêm a senha (routerconn.redact não é exportado; aqui simplesmente não
// se interpola creds.Password em mensagem nenhuma).
func login(ctx context.Context, session *routerconn.Session, creds routerconn.Credentials) error {
	if _, err := session.ReadUntil(ctx, usernamePrompt); err != nil {
		return fmt.Errorf("à espera do pedido de utilizador: %w", err)
	}
	if err := session.WriteLine(ctx, creds.Username); err != nil {
		return err
	}
	if _, err := session.ReadUntil(ctx, passwordPrompt); err != nil {
		return fmt.Errorf("à espera do pedido de senha: %w", err)
	}
	if err := session.WriteLine(ctx, creds.Password); err != nil {
		return err
	}
	text, err := session.ReadUntil(ctx, promptMarker, loginFailed)
	if err != nil {
		return fmt.Errorf("à espera do sucesso da entrada: %w", err)
	}
	if strings.Contains(text, loginFailed) {
		return ErrAuth
	}
	return nil
}
