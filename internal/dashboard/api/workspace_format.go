package api

import (
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	tokenUnit   = 1000
	resetLayout = "02/01 15:04"
	fillBase    = "ws-fill"
)

func tokenShort(n int64) string {
	if n < tokenUnit {
		return strconv.FormatInt(n, 10)
	}
	return strconv.FormatFloat(float64(n)/tokenUnit, 'f', 1, 64) + "k"
}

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

func resetDate(t time.Time) string {
	return t.Local().Format(resetLayout)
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
