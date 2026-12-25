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

	Thinking     string
	DraftTitle   string
	Dismiss      string
	Conversation string
	Limit        string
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
	"chat.error.companion_busy",
	"chat.error.companion_off",
	"chat.error.companion_text_too_long",
	"ws.talk.hint",
	"ws.talk.placeholder",
	"ws.talk.input",
	"ws.talk.tokens",
	"ws.talk.use",
	"ws.talk.replace",
	"ws.talk.copy",
	"ws.talk.unknown_lead",
	"ws.talk.you",
	"ws.talk.notice",
	"ws.talk.copied",
	"ws.talk.leads",
}

func newMessageView(page web.Page) *messageView {
	labels := make(map[string]string, len(messageLabelKeys))
	for _, key := range messageLabelKeys {
		labels[key] = page.T(key)
	}
	labels["ws.talk.name"] = page.T(wsKeyCompanionName)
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

		Thinking:     page.T("ws.talk.thinking", page.T(wsKeyCompanionName)),
		DraftTitle:   page.T("ws.talk.draft"),
		Dismiss:      page.T("ws.talk.dismiss"),
		Conversation: page.T("ws.talk.conversation"),
		Limit:        page.T("ws.talk.limit", page.T(wsKeyCompanionName)),
	}
}
