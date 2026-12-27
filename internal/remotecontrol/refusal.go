package remotecontrol

import "regexp"

var grantPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// refusal e uma recusa ao outro no, com o estado HTTP.
type refusal struct {
	status int
	reason string
}

func (r refusal) Error() string { return r.reason }
