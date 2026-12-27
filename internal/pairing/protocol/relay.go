package protocol

// RelayMessage e o que um no diz sobre a repartilha (A->B->C) na resposta
// assinada do status. Um no antigo nao a envia: conta como nao saber o que e um
// acesso a favor de outro, e por isso ninguem lhe repassa servicos.
type RelayMessage struct {
	// Services: o que este no repassa a quem pergunta, de outros donos.
	Services []RelayService `json:"services,omitempty"`
	// Targets: a quem este no repassa os servicos de quem pergunta.
	Targets []RelayTarget `json:"targets,omitempty"`
}

// RelayService e um servico de um terceiro, alcancado por quem o anuncia.
type RelayService struct {
	Service          string `json:"service"`
	Owner            string `json:"owner"`
	OwnerFingerprint string `json:"ownerFingerprint"`
}

// RelayTarget e um no que usa um servico meu por intermedio de quem o anuncia.
type RelayTarget struct {
	Service     string `json:"service"`
	Node        string `json:"node"`
	Fingerprint string `json:"fingerprint"`
}
