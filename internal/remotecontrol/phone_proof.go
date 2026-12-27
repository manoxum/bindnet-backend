package remotecontrol

// offered e a prova da senha do celular que acompanha um pedido ate ele perguntar.
// So em memoria: se o servidor reiniciar, a pessoa confirma no celular.
type offered struct{ grant, proof string }

func (s *Service) offer(id, grantID, proof string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.proofs, id)
	if proof != "" {
		s.proofs[id] = offered{grantID, proof}
	}
}

func (s *Service) offered(id, grantID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if found := s.proofs[id]; found.grant == grantID {
		return found.proof
	}
	return ""
}
