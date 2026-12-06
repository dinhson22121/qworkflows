package api

import (
	"math"
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	agentTemplate  = "agent.html"
	agentTitleKey  = "agent.title"
	agentBodyClass = "agent-body"
	typingScript   = "typing.js"
	terminalScript = "terminal.js"
	summaryOnly    = math.MaxInt64
)

type agentPageView struct {
	web.Page
	ID            string
	Avatar        string
	Heading       string
	Subtitle      string
	Status        string
	StatusLabel   string
	LabelRunning  string
	LabelFinished string
	TokenLabel    string
	DurationLabel string
	ParentID      string
}

func (h handler) agentPage(w http.ResponseWriter, r *http.Request) {
	id, ok := agentIDFrom(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	detail, found := h.deps.Get.Execute(id, application.MessageQuery{AfterSeq: summaryOnly}, h.deps.Now())
	if !found {
		http.NotFound(w, r)
		return
	}
	page := web.NewPage(h.deps.Bundle, r, agentTitleKey, agentBodyClass, typingScript, terminalScript)
	h.deps.Renderer.Render(w, http.StatusOK, agentTemplate, newAgentPageView(page, detail.Summary))
}

func newAgentPageView(page web.Page, s application.Summary) agentPageView {
	translate := page.T
	family := capitalize(s.ModelFamily)
	return agentPageView{
		Page:          page,
		ID:            s.ID,
		Avatar:        avatarLetter(family),
		Heading:       family + " · " + headingType(s),
		Subtitle:      joinNonEmpty(teamLabel(translate, s.Team), domain.Redact(s.Description), s.Project),
		Status:        s.Status,
		StatusLabel:   translate(agentStatusKey(s.Status)),
		LabelRunning:  translate(keyStatusRunning),
		LabelFinished: translate(keyStatusFinished),
		TokenLabel:    translate(keyAgentTokens, groupThousands(s.Tokens.Total(), thousandsSeparator(i18n.Lang(page.Lang)))),
		DurationLabel: formatDuration(s.Duration),
		ParentID:      s.ParentID,
	}
}
