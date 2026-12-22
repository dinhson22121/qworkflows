package api

import (
	"net/url"
	"strings"
)

const (
	fillBase = "ws-fill"
)

func familyTone(family string) string {
	return strings.TrimPrefix(familyClass(family), "fam-")
}

func chipClass(family string) string {
	return "chip-" + familyTone(family)
}

func strokeClass(family string) string {
	return "stroke-" + familyTone(family)
}

func backgroundClass(family string) string {
	return "bg-" + familyTone(family)
}

func fillClass(percent int) string {
	return joinNonEmpty(" ", fillBase, pctClass(percent))
}

func agentSelectHref(id string) string {
	return workspacePath + "?" + queryAgent + "=" + url.QueryEscape(id)
}

func messagesURL(id string) string {
	return "/api/agents/" + url.PathEscape(id) + "/messages"
}

func streamURL(id string) string {
	return "/api/events?agent=" + url.QueryEscape(id)
}
