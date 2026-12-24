package api

import (
	"net/url"
)

func agentSelectHref(id string) string {
	return workspacePath + "?" + queryAgent + "=" + url.QueryEscape(id)
}

func messagesURL(id string) string {
	return "/api/agents/" + url.PathEscape(id) + "/messages"
}

func streamURL(id string) string {
	return "/api/events?agent=" + url.QueryEscape(id)
}
