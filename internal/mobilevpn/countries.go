package mobilevpn

import (
	"context"
	"net/http"
	"sync"
)

// countryList guarda a ultima lista de paises lida do vpn-egress: o app
// pergunta pela permissao em ciclo e isso nao pode manter o contentor ligado.
type countryList struct {
	mutex sync.Mutex
	codes []string
}

// countries le a lista se o vpn-egress estiver ligado; parado, serve a
// guardada. So o arranca quando ainda nao ha nenhuma.
func (s *Service) countries(ctx context.Context) []string {
	s.known.mutex.Lock()
	defer s.known.mutex.Unlock()
	client := s.egress.Passive()
	if len(s.known.codes) == 0 {
		client = s.egress
	}
	var overview struct {
		Countries []struct {
			Code string `json:"code"`
		} `json:"countries"`
	}
	// Sem o vpn-egress a lista fica vazia: o celular ainda pode pedir «automático».
	if client.Call(ctx, http.MethodGet, "/vpn/overview", nil, &overview) == nil {
		s.known.codes = nil
		for _, country := range overview.Countries {
			s.known.codes = append(s.known.codes, country.Code)
		}
	}
	return append([]string{}, s.known.codes...)
}
