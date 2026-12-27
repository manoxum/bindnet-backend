package remotecontrol

import "time"

// offered e a prova do PIN ou da senha do celular que acompanha um pedido ate ele perguntar.
// So em memoria: se o servidor reiniciar, a pessoa confirma no celular.
type offered struct {
	grant, proof string
	// before: o acordo ativo que o pedido veio substituir; um PIN errado nao o deita fora.
	before *Grant
}

func (s *Service) offer(id string, o offered) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.proofs, id)
	if o.proof != "" {
		s.proofs[id] = o
	}
}

func (s *Service) offered(id, grantID string) offered {
	s.mu.Lock()
	defer s.mu.Unlock()
	if found := s.proofs[id]; found.grant == grantID {
		return found
	}
	return offered{}
}

// turnedAway acaba um pedido com PIN ou senha que o celular nao reconheceu: ninguem la foi
// incomodado, e o acordo que havia volta a valer.
func (g *Grant) turnedAway(o offered, now time.Time) {
	if o.before != nil && (o.before.ExpiresAt == nil || o.before.ExpiresAt.After(now)) {
		*g = *o.before
		return
	}
	g.State = StateDeclined
}

// refusals: porque e que o celular nao abriu, dito a quem escreveu o segredo.
var refusals = map[string]string{
	"none":    " ainda não tem PIN nem senha para entrar nele. Defina-os no app, em Nós.",
	"wrong":   " não reconheceu o PIN ou a senha. Vale o que se definiu no app desse celular.",
	"far":     " não reconheceu a senha. De longe, o PIN não abre.",
	"locked":  " recusa entradas durante 15 minutos, por tentativas erradas a mais.",
	"partial": " não dá isto com PIN nem senha: peça e espere.",
}
