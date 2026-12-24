package api

import (
	"cmp"
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
)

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
	return indexByKey(x.h.deps.List.Execute(user))
}

func indexByKey(sessions []application.SessionInfo) (map[string]string, map[string]bool) {
	leadByKey := make(map[string]string, len(sessions))
	waitingByKey := make(map[string]bool)
	for _, s := range sessions {
		key := cmp.Or(s.CLISessionID, s.ID)
		leadByKey[key] = s.ID
		if isWaiting(s) {
			waitingByKey[key] = true
		}
	}
	return leadByKey, waitingByKey
}
