package hostshare

import (
	"context"
	"errors"
	"io"
	"log"
	"slices"

	"bindnet/backend/internal/files/relay/hub"
)

// ClientID identifica no relay as partilhas servidas pelo proprio backend.
const ClientID = "bindnet-server"

const chunk = 1 << 20

// Run atende os pedidos como uma aba atenderia.
func (s *Service) Run(ctx context.Context) {
	busy := make(chan struct{}, 16)
	for ctx.Err() == nil {
		events, generation := s.hub.Attach(ClientID)
		s.listen(ctx, events, busy)
		s.hub.Detach(ClientID, generation)
	}
}

func (s *Service) listen(ctx context.Context, events <-chan hub.Event, busy chan struct{}) {
	for {
		select {
		case <-ctx.Done():
			return
		case event, open := <-events:
			if !open {
				return
			}
			if event.Type == "rescan" {
				go s.rescan(event.Share)
				continue
			}
			select {
			case busy <- struct{}{}:
				go func() {
					defer func() { <-busy }()
					if err := s.send(ctx, event); err != nil {
						log.Printf("[backend] ficheiros: nao se serviu da pasta do servidor: %v", err)
						s.hub.Refuse(ClientID, event.Share, event.Transfer, false)
					}
				}()
			default:
				s.hub.Refuse(ClientID, event.Share, event.Transfer, false)
			}
		}
	}
}

func (s *Service) send(ctx context.Context, event hub.Event) error {
	share, found := s.find(event.Share)
	transfer := s.hub.Transfer(event.Transfer)
	if !found || transfer == nil {
		return errGone
	}
	root, entries, err := open(s.host, share.Path, share.Kind)
	if err != nil {
		return err
	}
	defer root.Close()
	if !slices.Contains(entries, hub.Entry{Path: event.Path, Size: event.Size}) || event.Start < 0 || event.End > event.Size || event.Start >= event.End {
		return errors.New("o ficheiro mudou")
	}
	file, err := root.Open(event.Path)
	if err != nil {
		return err
	}
	defer file.Close()
	for offset := event.Start; offset < event.End; {
		data := make([]byte, min(chunk, event.End-offset))
		if _, err := file.ReadAt(data, offset); err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if s.hub.Push(ctx, transfer, offset, data) != nil {
			return nil // quem descarregava desistiu
		}
		offset += int64(len(data))
	}
	return nil
}

func (s *Service) rescan(id string) {
	share, found := s.find(id)
	if !found {
		return
	}
	root, entries, err := open(s.host, share.Path, share.Kind)
	if err != nil {
		return
	}
	root.Close()
	if _, err := s.hub.Update(ClientID, id, entries); err != nil {
		log.Printf("[backend] ficheiros: lista da pasta do servidor nao atualizada: %v", err)
	}
}
