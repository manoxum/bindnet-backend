package protocol

import "errors"

// PeerStatus e o estado HTTP com que o outro no recusou; 0 se nao respondeu.
func PeerStatus(err error) int {
	var refused *PeerError
	if errors.As(err, &refused) {
		return refused.Status
	}
	return 0
}
