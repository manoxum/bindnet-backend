package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/auth/secondstep"
	"bindnet/backend/internal/notify"
	"bindnet/backend/internal/platform/db"
)

const usage = `Uso: backend second-step status|reset
  status  diz se o segundo passo da entrada no painel está ligado
  reset   desliga-o: volta a entrar-se só com o utilizador e a senha`

// runCommand trata das ordens dadas no servidor e diz se havia alguma. So corre
// quem ja manda neste computador (docker ou root): e a saida de quem perdeu o
// telefone, as chaves e os codigos de recuperacao.
func runCommand(arguments []string) bool {
	if len(arguments) == 0 {
		return false
	}
	log.SetFlags(0)
	if len(arguments) != 2 || arguments[0] != "second-step" || arguments[1] != "status" && arguments[1] != "reset" {
		log.Fatal(usage)
	}
	database, err := db.Open()
	if err != nil {
		log.Fatalf("[backend] erro ao conectar no Postgres: %v", err)
	}
	defer database.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	step := secondstep.New(database, secondstep.DefaultKeyPath)
	state, err := step.State(ctx)
	if err != nil {
		log.Fatalf("[backend] erro ao ler o segundo passo: %v", err)
	}
	if !state.Enabled() {
		fmt.Fprintln(os.Stdout, "O segundo passo está desligado: entra-se só com o utilizador e a senha.")
		return true
	}
	fmt.Fprintf(os.Stdout, "Segundo passo ligado. Código temporário: %t. Chaves de acesso: %d. Códigos de recuperação por usar: %d.\n",
		state.CodeSince != nil, len(state.Passkeys), state.Recovery)
	if arguments[1] == "status" {
		return true
	}
	if err := step.Reset(ctx); err != nil {
		log.Fatalf("[backend] erro ao desligar o segundo passo: %v", err)
	}
	// A auditoria pertence ao backend que esta a correr; o sino fica na base, e
	// assim o dono fica a saber mesmo que nao tenha sido ele.
	notify.Publish(ctx, database, "system", "Segundo passo desligado no servidor",
		"O segundo passo da entrada no painel foi desligado por um comando neste servidor. Se não foi você, mude a senha.", "/settings", true)
	fmt.Fprintln(os.Stdout, "Desligado. Entre com o utilizador e a senha e volte a ligá-lo nas configurações.")
	return true
}

func registerSecondStep(deps featureDeps) {
	step := secondstep.New(deps.db, secondstep.DefaultKeyPath)
	auth.UseSecondStep(deps.mux, deps.admin, step, deps.audit, func(title, message string) {
		// Os canais externos podem demorar: a entrada nao espera por eles.
		go notify.Publish(context.Background(), deps.db, "system", title, message, "/settings", true)
	})
}
