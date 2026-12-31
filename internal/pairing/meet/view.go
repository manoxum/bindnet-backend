package meet

import (
	"context"
	"errors"
	"log"
	"net/netip"
	"time"

	"bindnet/backend/internal/pairing/meet/byid"
	"bindnet/backend/internal/pairing/model"
)

// Estados de um encontro, tal como o painel os mostra.
const (
	Seeking  = "seeking"  // a bater a porta do outro
	Sending  = "sending"  // ligados; o pedido vai a caminho
	Asked    = "asked"    // este no pediu, e o outro tem de aceitar
	Received = "received" // o outro pediu, e aceita-se aqui
	Linked   = "linked"   // ja estavam emparelhados: ha ligacao direta outra vez
	Failed   = "failed"
)

var (
	errNotP2P   = errors.New("o «Endereço P2P» é um IPv4 público e a porta que o outro Bindnet mostra, por exemplo 203.0.113.7:41822")
	errSelf     = errors.New("esse é o endereço P2P deste computador; cole o do outro")
	errTooMany  = errors.New("já anda à procura de outros Bindnets; espere ou cancele")
	errSilence  = "o outro Bindnet não respondeu em 5 minutos. Confirme que ele está atualizado, com a página do endereço P2P aberta, e que colou lá o endereço deste. Para tentar de novo, cancele nos dois, espere um minuto, copie outra vez os endereços (mudam de vez em quando) e comece pelo que corre em Docker"
	symmetric   = "a rede deste computador usa outra porta para cada destino (NAT simétrico, comum em dados móveis): o outro lado só o consegue encontrar se a rede dele aceitar qualquer porta. Se não resultar, use outra rede ou um gateway https://"
	errNobody   = errors.New("não se ligou a esse ID em 5 minutos. Há redes que não deixam ligar diretamente (sobretudo dados móveis e operadoras que partilham o IP entre clientes): ligue um dos dois a outra rede, ou use um gateway https://.")
	errOtherID  = errors.New("quem respondeu não tem o ID escrito; o pedido foi cancelado")
	sameNetwork = "os dois saem pelo mesmo endereço público: se estiverem na mesma rede, use antes o IP local e a porta, por exemplo 192.168.1.20:8531"
)

// Discoverable diz se este Bindnet se deixa encontrar pelo ID na internet, e
// SetDiscoverable muda-o (Run apanha a mudanca em segundos).
func (s *Service) Discoverable(ctx context.Context) bool { return byid.Enabled(ctx, s.DB) }

func (s *Service) SetDiscoverable(ctx context.Context, on bool) error {
	return byid.SetEnabled(ctx, s.DB, on)
}

// View e o que o painel mostra de um encontro.
type View struct {
	ID      string `json:"id"`
	Address string `json:"address"`
	// Own e o endereco deste computador, que o outro lado tambem deve colar.
	Own       string `json:"own,omitempty"`
	State     string `json:"state"`
	Message   string `json:"message,omitempty"`
	PeerName  string `json:"peerName,omitempty"`
	PairingID string `json:"pairingId,omitempty"`
}

type meeting struct {
	View
	at     netip.AddrPort
	byID   string // o ID procurado na DHT; "" num endereco colado
	terms  model.Terms
	cancel context.CancelFunc
	// symmetric: o NAT deste computador da outra porta a cada destino.
	symmetric bool
	ended     time.Time
}

// end acaba a procura; com s.mu.
func (m *meeting) end(state, message string) {
	m.State, m.Message, m.ended = state, message, time.Now()
	m.cancel()
}

// StartByID procura o Bindnet de id na DHT publica e pede-lhe o emparelhamento.
func (s *Service) StartByID(ctx context.Context, id string, terms model.Terms) (View, error) {
	if err := terms.Validate(); err != nil {
		return View{}, err
	}
	s.defaults()
	if _, err := s.look(ctx); err != nil { // sem internet direta nao ha por onde
		return View{}, err
	}
	searching, cancel := context.WithTimeout(context.Background(), patience)
	m := &meeting{View: View{ID: model.NewID(), Address: id, State: Seeking}, terms: terms, cancel: cancel, byID: id}
	s.mu.Lock()
	defer s.mu.Unlock()
	active := 0
	for old, one := range s.meetings {
		switch {
		case one.State == Seeking && one.byID == id:
			one.end(Failed, "recomeçada")
			delete(s.meetings, old)
		case one.State == Seeking:
			active++
		case time.Since(one.ended) > history:
			delete(s.meetings, old)
		}
	}
	if active >= maxMeetings {
		cancel()
		return View{}, errTooMany
	}
	s.meetings[m.ID] = m
	go s.searchByID(searching, m)
	go s.checkNAT(searching, m)
	return m.View, nil
}

func (s *Service) searchByID(ctx context.Context, m *meeting) {
	met, err := s.finder.Find(ctx, m.byID, func(step string) { s.change(m, func() { m.Message = step }) })
	if err != nil {
		s.change(m, func() {
			text := err.Error()
			if errors.Is(err, context.DeadlineExceeded) {
				text = errNobody.Error() + " Último passo: " + m.Message + "."
				if m.symmetric {
					text += " Além disso, " + symmetric + "."
				}
				log.Printf("[backend] pelo ID: 5 minutos sem resultado; último passo: %s", m.Message)
			}
			m.end(Failed, text)
		})
		return
	}
	s.mu.Lock()
	wanted := m.State == Seeking
	m.at = met.Conn.Remote()
	s.mu.Unlock()
	if !wanted {
		met.Conn.Close()
		return
	}
	me, err := s.Identity(ctx)
	if err != nil {
		met.Conn.Close()
		return
	}
	// Procurando-se os dois, segue um so pedido (ver joined).
	s.joined(met.Conn, me.Fingerprint, hello{Hello: met.Peer, Wants: met.Both}, m, met.Dialed)
}

// searching: ha uma procura pelo ID; com s.mu.
func (s *Service) searching() bool {
	for _, m := range s.meetings {
		if m.State == Seeking && m.byID != "" {
			return true
		}
	}
	return false
}
