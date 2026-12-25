package api

import "net/url"

const (
	toneWorking   = "working"
	toneThinking  = "thinking"
	toneReplied   = "replied"
	activityWait  = "waiting"
	activityThink = "thinking"
	activityDone  = "replied"
)

func workspaceHref(id string, leadByCLI map[string]string) string {
	if leadID, ok := leadByCLI[id]; ok {
		return workspacePath + "?" + queryLead + "=" + url.QueryEscape(leadID)
	}
	return agentSelectHref(id)
}

func activityTone(kind string) string {
	switch kind {
	case activityThink, activityWait:
		return toneThinking
	case activityDone:
		return toneReplied
	default:
		return toneWorking
	}
}
