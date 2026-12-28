package hostdir

// No Windows o que se cria herda as permissoes da pasta.
func (h HostDir) ownLikeRoot(string) {}
