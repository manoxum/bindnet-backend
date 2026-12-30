package remotecontrol

import "net/http"

// screenProjectAction trata "project-monitor" e "project-monitor-stop" dentro
// do switch de registerActions; devolve true quando ja tratou a acao (e ja
// respondeu), para o chamador so voltar.
func screenProjectAction(w http.ResponseWriter, r *http.Request, control, s *Service, action, id string, record func(*http.Request, string, Node)) bool {
	if action != "project-monitor" && action != "project-monitor-stop" {
		return false
	}
	if s.kind == Display {
		http.NotFound(w, r)
		return true
	}
	var node Node
	var err error
	if action == "project-monitor-stop" {
		node, err = control.StopProjectMonitor(r.Context(), id)
	} else {
		var pin struct {
			Monitor string `json:"monitor"`
		}
		if !decode(w, r, &pin) {
			return true
		}
		node, err = control.ProjectMonitor(r.Context(), id, pin.Monitor)
	}
	if err == nil {
		record(r, s.kind.table+"_"+action, node)
	}
	reply(w, node, err)
	return true
}
