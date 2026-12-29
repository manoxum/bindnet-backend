package folders

import (
	"context"
	"errors"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing"
)

// SetTerms: o dono muda, numa partilha ja feita, se o outro pode alterar e ate quando. minutes nil
// mantem o prazo; um numero conta a partir de agora. O que tira direitos vale logo deste lado; o que
// os da so vale depois de o outro saber.
func (s *Service) SetTerms(ctx context.Context, id string, write bool, minutes *int) (Folder, error) {
	f, p, err := s.find(ctx, id)
	if err != nil {
		return f, err
	}
	if f.Direction != Out || !f.open() {
		return f, errors.New("só quem partilha a pasta, enquanto a partilha valer, muda o que o outro pode fazer")
	}
	wider := write && !f.Write
	if minutes != nil {
		if *minutes < 0 || *minutes > maxMinutes {
			return f, errors.New("validade inválida")
		}
		wider = wider || *minutes == 0 || f.ExpiresAt != nil && time.Now().Add(time.Duration(*minutes)*time.Minute).After(*f.ExpiresAt)
	}
	tell := func() error {
		err := s.send(ctx, p, Message{Action: "terms", ShareID: id, Write: write, Minutes: termsMinutes(minutes)})
		if pairing.PeerStatus(err) == http.StatusBadRequest {
			return errOldTerms
		}
		return err
	}
	if wider {
		if err := tell(); err != nil {
			return f, err
		}
	}
	f, err = s.update(ctx, id, func(f *Folder) error {
		if !f.open() {
			return errChanged
		}
		f.retime(write, minutes, time.Now())
		return nil
	})
	if err == nil {
		// Quem estava ligado volta a ligar, ja com o que agora vale.
		s.relay.Cut(id)
		if !wider {
			// O dono ja cumpre; se o aviso nao chegar, o outro so fica sem saber.
			_ = tell()
		}
	}
	return f, err
}

var errOldTerms = errors.New("o outro Bindnet ainda não sabe mudar uma partilha já feita; atualize-o ou pare-a e partilhe de novo")

// keepMinutes, na mensagem entre nos, diz que o prazo nao muda.
const keepMinutes = -1

func termsMinutes(minutes *int) int {
	if minutes == nil {
		return keepMinutes
	}
	return *minutes
}

func (f *Folder) retime(write bool, minutes *int, now time.Time) {
	f.Write = write
	if minutes == nil {
		return
	}
	f.Minutes, f.ExpiresAt = *minutes, nil
	if f.State == StateActive && *minutes > 0 {
		at := now.Add(time.Duration(*minutes) * time.Minute)
		f.ExpiresAt = &at
	}
}

// changed aplica o que o dono, o outro no, mudou.
func (f *Folder) changed(m Message) error {
	if f.Direction != In || !f.open() || m.Minutes < keepMinutes || m.Minutes > maxMinutes {
		return refusal{http.StatusGone, "esta partilha já não existe"}
	}
	var minutes *int
	if m.Minutes != keepMinutes {
		minutes = &m.Minutes
	}
	f.retime(m.Write, minutes, time.Now())
	return nil
}
