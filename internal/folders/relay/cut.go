package relay

// Cut acaba ja com as ligacoes de uma partilha.
func (r *Relay) Cut(folder string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for one := range r.streams {
		if one.Folder == folder {
			one.close()
		}
	}
}

// Alive diz quantas ligacoes de uma partilha ainda nao foram cortadas.
func (r *Relay) Alive(folder string) (alive int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for one := range r.streams {
		if one.Folder == folder && one.ctx.Err() == nil {
			alive++
		}
	}
	return alive
}

// Check acaba com as ligacoes que valid ja nao deixa passar.
func (r *Relay) Check(valid func(*Stream) bool) {
	r.mu.Lock()
	open := make([]*Stream, 0, len(r.streams))
	for one := range r.streams {
		open = append(open, one)
	}
	r.mu.Unlock()
	for _, one := range open {
		if !valid(one) {
			one.close()
		}
	}
}
