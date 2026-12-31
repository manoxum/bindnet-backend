package bindnetid

import (
	"errors"

	"bindnet/backend/internal/pairing/model"
)

var (
	// ErrNotFound: sem servidor de resolucao, um ID so se encontra ao alcance da busca.
	ErrNotFound = errors.New("nenhum Bindnet com esse ID foi encontrado na rede local (ou por cabo USB). " +
		"Para o procurar pela internet ligue «Encontrar pelo ID pela internet» (painel web, Configurações → Internet direta; ou programa de computador, Definições) neste e no outro Bindnet. " +
		"Sem isso use a opção avançada: IP e porta, endereço https:// do gateway ou endereço P2P. Se for um celular, use «Procurar celular»")
	// ErrAmbiguous: dois servidores diferentes com o mesmo ID; nao se escolhe por ninguem.
	ErrAmbiguous = errors.New("há dois Bindnets diferentes com esse ID; não se escolhe nenhum: use a opção avançada com o endereço certo")
	ErrSelf      = errors.New("esse é o ID deste computador; escreva o do outro")
)

// Resolve procura o ID entre os Bindnets vistos agora. Devolve o primeiro endereco e os
// outros do mesmo servidor.
func Resolve(id, own string, found []model.Found) (address string, extra []string, err error) {
	if Of(own) == id {
		return "", nil, ErrSelf
	}
	fingerprint := ""
	for _, one := range found {
		switch {
		case one.Address == "" || Of(one.Fingerprint) != id:
		case fingerprint == "":
			fingerprint, address = one.Fingerprint, one.Address
		case one.Fingerprint != fingerprint:
			return "", nil, ErrAmbiguous
		case one.Address != address:
			extra = append(extra, one.Address)
		}
	}
	if fingerprint == "" {
		return "", nil, ErrNotFound
	}
	return address, extra, nil
}
