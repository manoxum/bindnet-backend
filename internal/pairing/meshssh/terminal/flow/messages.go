// Package flow e o que passa entre o browser e o terminal: mensagens de controle
// em texto (JSON), bytes do terminal em binario e contrapressao nos dois sentidos.
package flow

import (
	"encoding/json"
	"errors"
)

// Tipos de mensagem do browser.
const (
	TypeOpen   = "open"   // a primeira: bilhete, conta SSH e tamanho
	TypeResize = "resize" // tamanho novo
	TypeAck    = "ack"    // bytes que o terminal do browser ja desenhou
	TypeKeep   = "keep"   // a pessoa continua ali
)

// Tipos de mensagem para o browser.
const (
	TypeWaiting = "waiting" // a ligar, ou a espera da aprovacao do dono
	TypeReady   = "ready"
	TypeTaken   = "taken" // bytes escritos que o outro lado ja recebeu
	TypeIdle    = "idle"  // vai fechar por inatividade
	TypeClosed  = "closed"
)

// MaxMessage limita cada mensagem do browser.
const MaxMessage = 32 << 10

const (
	maxColumns = 1000
	maxRows    = 500
)

// Request e uma mensagem do browser.
type Request struct {
	Type     string `json:"type"`
	Ticket   string `json:"ticket"`
	Username string `json:"username"`
	Password string `json:"password"`
	// TrustKey: impressao digital que a pessoa confirmou (no antigo).
	TrustKey string `json:"trustKey"`
	Columns  int    `json:"cols"`
	Rows     int    `json:"rows"`
	Bytes    int    `json:"bytes"`
}

// Notice e uma mensagem para o browser.
type Notice struct {
	Type    string `json:"type"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	// Known e Seen: chave de anfitriao guardada e apresentada.
	Known   string `json:"known,omitempty"`
	Seen    string `json:"seen,omitempty"`
	Bytes   int    `json:"bytes,omitempty"`
	Seconds int    `json:"seconds,omitempty"`
}

// Parse le uma mensagem. O erro nunca cita o conteudo, que pode ter a senha.
func Parse(data []byte) (Request, error) {
	var request Request
	if err := json.Unmarshal(data, &request); err != nil {
		return Request{}, errors.New("mensagem inválida")
	}
	switch request.Type {
	case TypeOpen, TypeResize:
		if request.Columns < 1 || request.Columns > maxColumns || request.Rows < 1 || request.Rows > maxRows {
			return Request{}, errors.New("tamanho do terminal inválido")
		}
	case TypeAck:
		if request.Bytes < 1 {
			return Request{}, errors.New("confirmação inválida")
		}
	case TypeKeep:
	default:
		return Request{}, errors.New("mensagem desconhecida")
	}
	return request, nil
}
