package phonenotices

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"time"
)

const (
	maxOrders = 10
	// Sem resposta neste tempo o pedido falha: responder muito depois já não é o que se quis.
	answerIn = 2 * time.Minute
	shownFor = 5 * time.Minute

	Waiting = "waiting"
	Done    = "done"
	Failed  = "failed"
)

// Order é o que o dono pede ao celular: "reply" ou "dismiss" num aviso vivo.
type Order struct {
	ID     string `json:"id"`
	Notice string `json:"notice"`
	Action string `json:"action"`
	Text   string `json:"text"`
}

type order struct {
	Order
	created time.Time
	state   string
	problem string
}

// OrderView diz em que ponto está um pedido; o texto não volta.
type OrderView struct {
	ID     string `json:"id"`
	Notice string `json:"notice"`
	Action string `json:"action"`
	State  string `json:"state"`
	Error  string `json:"error"`
}

var (
	errGone    = errors.New("essa notificação já não existe no celular")
	errNoReply = errors.New("essa notificação não permite isso")
	errEmpty   = errors.New("escreva a resposta")
	errBusy    = errors.New("há pedidos a mais à espera do celular")
)

// Ask regista o pedido; só vale para um aviso que o celular está a mostrar e que o permite.
func (s *Store) Ask(phoneID, noticeID, action, text string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.phones[phoneID]
	if p == nil {
		return "", errGone
	}
	index := slices.IndexFunc(p.notices, func(n Notice) bool { return n.ID == noticeID })
	if index < 0 {
		return "", errGone
	}
	notice := p.notices[index]
	switch {
	case action == "reply" && notice.Reply:
		if text = clean(text, maxReply); text == "" {
			return "", errEmpty
		}
	case action == "dismiss" && notice.Dismiss:
		text = ""
	default:
		return "", errNoReply
	}
	if len(p.pending(s.now())) >= maxOrders {
		return "", errBusy
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	id := hex.EncodeToString(random)
	p.orders = append(p.orders, &order{Order: Order{ID: id, Notice: noticeID, Action: action, Text: text}, created: s.now(), state: Waiting})
	return id, nil
}

// settle falha o que passou do prazo e esquece o que já se mostrou.
func (p *phone) settle(now time.Time) {
	for _, o := range p.orders {
		if o.state == Waiting && now.Sub(o.created) > answerIn {
			o.state, o.problem, o.Text = Failed, "o celular não respondeu a tempo", ""
		}
	}
	p.orders = slices.DeleteFunc(p.orders, func(o *order) bool { return now.Sub(o.created) > shownFor })
}

func (p *phone) pending(now time.Time) []Order {
	p.settle(now)
	list := []Order{}
	for _, o := range p.orders {
		if o.state == Waiting {
			list = append(list, o.Order)
		}
	}
	return list
}

func (p *phone) finish(results []Result) {
	for _, result := range results {
		for _, o := range p.orders {
			if o.ID != result.ID || o.state != Waiting {
				continue
			}
			o.state, o.problem, o.Text = Done, "", ""
			if !result.OK {
				o.state, o.problem = Failed, clean(result.Error, maxTitle)
			}
		}
	}
}

func (p *phone) view(now time.Time) []OrderView {
	p.settle(now)
	list := []OrderView{}
	for _, o := range p.orders {
		list = append(list, OrderView{ID: o.ID, Notice: o.Notice, Action: o.Action, State: o.state, Error: o.problem})
	}
	return list
}
