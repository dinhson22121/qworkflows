package api

import "net/http"

// LeadIndex lets the Workspace link recorded agents to their leads and mark approvals. It renders nothing.
type LeadIndex struct {
	h handler
}

func NewLeadIndex(deps Deps) LeadIndex {
	return LeadIndex{h: handler{deps: withDefaults(deps)}}
}

func (x LeadIndex) Index(r *http.Request) (leadByCLI map[string]string, waitingCLI map[string]bool) {
	user := x.h.userOf(r)
	if user == "" {
		return nil, nil
	}
	sessions := x.h.deps.List.Execute(user)
	return cliSessionMap(sessions), cliWaitingMap(sessions)
}
