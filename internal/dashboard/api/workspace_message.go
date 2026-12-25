package api

import (
	"encoding/json"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

type messageView struct {
	Labels      string
	To          string
	Input       string
	Placeholder string
	Send        string
	Hint        string
	Open        string
	Start       string
	NoProjects  string
	Enlarge     string
}

var messageLabelKeys = []string{
	"ws.message.sent",
	"ws.message.kept",
	"ws.message.waiting",
	"chat.error.generic",
	"chat.error.network",
	"chat.error.unauthorized",
	"chat.error.not_found",
	"chat.error.empty_text",
	"chat.error.text_too_long",
	"chat.error.body_too_large",
	"chat.error.lead_not_ready",
	"chat.error.lead_busy",
	"chat.error.session_stopped",
	"chat.error.delivery_failed",
	"chat.error.unsupported_platform",
	"chat.error.internal_error",
}

func newMessageView(page web.Page) *messageView {
	labels := make(map[string]string, len(messageLabelKeys))
	for _, key := range messageLabelKeys {
		labels[key] = page.T(key)
	}
	data, _ := json.Marshal(labels)
	return &messageView{
		Labels:      string(data),
		To:          page.T("ws.message.to"),
		Input:       page.T("ws.message.input"),
		Placeholder: page.T("ws.message.placeholder"),
		Send:        page.T("chat.compose.send"),
		Hint:        page.T("ws.message.hint", page.T(wsKeyCompanionName)),
		Open:        page.T("ws.message.open"),
		Start:       page.T("ws.message.start"),
		NoProjects:  page.T("ws.message.no_projects"),
		Enlarge:     page.T("ws.enlarge"),
	}
}
