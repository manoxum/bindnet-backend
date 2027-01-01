// Package domain e o dominio base deste Bindnet, debaixo do qual ficam o portal
// (bindnet.<base>), o painel (admin.bindnet.<base>) e o nginx (nginx.<base>).
// Escolhe-se no primeiro arranque e nao muda: os certificados e as chaves de
// acesso ficam presos a ele.
package domain

import (
	"errors"
	"regexp"
	"strings"
)

// Legacy e o dominio das instalacoes anteriores a escolha.
const Legacy = "local.com"

// Shared e o dominio em que abrem aqui os servicos de outro no (loja.ana.bnet.com -> loja.local.com), seja qual
// for o dominio base. E fixo: se viesse do outro no, ele podia pedir nomes de um site da Internet.
const Shared = Legacy

// Key e a chave de dns_config, que o dns-provider e o worker tambem leem.
const Key = "BASE_DOMAIN"

// base escreve-se uma vez, no arranque, antes de haver rotas.
var base = Legacy

// Set fixa o dominio base ja validado.
func Set(value string) { base = value }

func Base() string     { return base }
func Portal() string   { return "bindnet." + base }
func Admin() string    { return "admin.bindnet." + base }
func Nginx() string    { return "nginx." + base }
func AdminURL() string { return "https://" + Admin() }

// Reserved sao os nomes do proprio Bindnet.
func Reserved() []string { return []string{Portal(), Admin(), Nginx()} }

// ReservedShared sao os do Bindnet em Shared. Ninguem os pode ocupar, mesmo com outro dominio base: o
// programa do computador e os favoritos antigos procuram ai o painel.
func ReservedShared() []string {
	return []string{"bindnet." + Shared, "admin.bindnet." + Shared, "nginx." + Shared}
}

var label = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// Parse normaliza e valida um dominio escolhido por uma pessoa.
func Parse(raw string) (string, error) {
	value := strings.Trim(strings.ToLower(strings.TrimSpace(raw)), ".")
	if value == "" || len(value) > 200 {
		return "", errors.New("indique o domínio base, por exemplo casa.lan")
	}
	labels := strings.Split(value, ".")
	for _, part := range labels {
		if !label.MatchString(part) {
			return "", errors.New("o domínio só leva letras sem acentos, números, hífenes e pontos")
		}
	}
	if strings.Trim(labels[len(labels)-1], "0123456789") == "" || labels[len(labels)-1] == "localhost" {
		return "", errors.New("o domínio não pode ser um endereço IP nem terminar em localhost")
	}
	// O painel reconhece cada superficie pelo inicio do nome.
	if labels[0] == "bindnet" || labels[0] == "admin" || labels[0] == "nginx" {
		return "", errors.New("o domínio não pode começar por bindnet, admin ou nginx: o Bindnet acrescenta esses nomes")
	}
	return value, nil
}
