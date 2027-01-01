package protocol

import (
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/path"
)

// requestMessage e o pedido de emparelhamento (emissor -> recetor).
// Consume diz se o emissor quer usar os servicos do recetor.
type RequestMessage struct {
	ID            string     `json:"id"`
	Fingerprint   string     `json:"fingerprint"`
	NodeName      string     `json:"nodeName"`
	Gateway       string     `json:"gateway,omitempty"`
	DiscoverPort  string     `json:"discoverPort"`
	Channels      []string   `json:"channels,omitempty"`
	PublicKey     string     `json:"publicKey"`
	CA            string     `json:"ca"`
	OfferEnabled  bool       `json:"offerEnabled"`
	OfferServices []string   `json:"offerServices"`
	OfferReshare  []string   `json:"offerReshare,omitempty"`
	Consume       bool       `json:"consume"`
	ExpiresAt     *time.Time `json:"expiresAt,omitempty"`
	// Mobile: o emissor e o app Android, que nao recebe ligacoes; a aceitacao
	// fica guardada aqui para ele a ler (GET /{id}/accept).
	Mobile bool `json:"mobile,omitempty"`
	// Commitment prende o emissor ao numero que so mostra depois da aceitacao;
	// InviteProof prova que leu o QR deste no (ver signing). Um no antigo nao
	// manda nenhum, e o pedido dele nao se aceita.
	Commitment  string `json:"commitment,omitempty"`
	InviteProof string `json:"inviteProof,omitempty"`
	// Wish: o que um celular quer logo a seguir, para quem aceita decidir tudo junto.
	Wish *model.Wish `json:"wish,omitempty"`
	// Way: por que caminho o emissor encontrou este no e o que mais tentou. Nao vem
	// assinado e so serve para mostrar; um no antigo nao o manda nem o le.
	Way *path.Way `json:"way,omitempty"`
}

// acceptMessage e a resposta do recetor que aceitou. Vem assinada com a chave
// partilhada, mas essa sai da PublicKey que vem nela: quem ela e so o codigo
// (Nonce) ou o convite (InviteProof) dizem.
type AcceptMessage struct {
	Fingerprint   string     `json:"fingerprint"`
	NodeName      string     `json:"nodeName"`
	Gateway       string     `json:"gateway,omitempty"`
	Channels      []string   `json:"channels,omitempty"`
	PublicKey     string     `json:"publicKey"`
	CA            string     `json:"ca"`
	OfferEnabled  bool       `json:"offerEnabled"`
	OfferServices []string   `json:"offerServices"`
	OfferReshare  []string   `json:"offerReshare,omitempty"`
	Consume       bool       `json:"consume"`
	ExpiresAt     *time.Time `json:"expiresAt,omitempty"`
	Nonce         string     `json:"nonce,omitempty"`
	InviteProof   string     `json:"inviteProof,omitempty"`
}

// RevealMessage mostra o numero do emissor: na resposta a aceitacao, ou no
// pedido POST /{id}/reveal de um celular, que le a aceitacao em vez de a receber.
type RevealMessage struct {
	Nonce string `json:"nonce"`
}

// WatchMessage leva a marca do que um celular pode usar (ver mobile.Watch).
type WatchMessage struct {
	Mark string `json:"mark"`
}

// identityMessage identifica o recetor na resposta ao pedido.
type IdentityMessage struct {
	Fingerprint string `json:"fingerprint"`
	NodeName    string `json:"nodeName,omitempty"`
	Protocol    int    `json:"protocol,omitempty"`
}

// statusMessage e o estado do emparelhamento visto pelo outro lado.
type StatusMessage struct {
	State       string `json:"state"`
	Fingerprint string `json:"fingerprint,omitempty"`
	// Protocol, Role e Confirmed so seguem em respostas assinadas: a assinatura
	// que este no conhece, o papel dele, e se a pessoa dele ja confirmou o codigo.
	Protocol      int      `json:"protocol,omitempty"`
	Role          string   `json:"role,omitempty"`
	Confirmed     bool     `json:"confirmed,omitempty"`
	OfferEnabled  bool     `json:"offerEnabled,omitempty"`
	OfferServices []string `json:"offerServices,omitempty"`
	OfferReshare  []string `json:"offerReshare,omitempty"`
	// OfferLocal: a oferta leva todos os servicos locais deste no (um no antigo cala-o).
	OfferLocal bool       `json:"offerLocal,omitempty"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	Gateway    string     `json:"gateway,omitempty"`
	// Seen e o endereco de onde o pedido chegou, visto daqui: se nao for dele, quem
	// pergunta esta atras de um NAT e abre ligacoes ate este no (ver behind).
	Seen string `json:"seen,omitempty"`
	// OfferMedia: por que meios este no aceita quem usa os seus servicos.
	OfferMedia []string `json:"offerMedia,omitempty"`
	// Relay so segue em respostas assinadas; ausente num Bindnet antigo.
	Relay *RelayMessage `json:"relay,omitempty"`
	// Channels e CA so seguem em respostas assinadas (pedido verificado):
	// depois de aceite, e a forma de os dois lados atualizarem os canais.
	Channels []string `json:"channels,omitempty"`
	CA       string   `json:"ca,omitempty"`
	// Authenticated diz que a resposta veio com assinatura valida (so o
	// cliente o preenche).
	Authenticated bool `json:"-"`
}
