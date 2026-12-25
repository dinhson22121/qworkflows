package api

import (
	"cmp"
	"math"
	"net/http"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	agentTemplate  = "agent.html"
	agentTitleKey  = "agent.title"
	agentBodyClass = "agent-body"
	sessionScript  = "session.js"
	streamScript   = "stream.js"
	typingScript   = "typing.js"
	terminalScript = "terminal.js"
	summaryOnly    = math.MaxInt64
)

type agentPageView struct {
	web.Page
	ID            string
	Avatar        string
	FamilyClass   string
	Heading       string
	HeadingID     string
	Subtitle      string
	Status        string
	StatusLabel   string
	LabelRunning  string
	LabelFinished string
	TokenLabel    string
	TokenTitle    string
	DurationLabel string
	ParentID      string
}

func (h handler) agentPage(w http.ResponseWriter, r *http.Request) {
	id, ok := agentIDFrom(r)
	if !ok {
		web.RenderNotFound(h.deps.Renderer, h.deps.Bundle, w, r)
		return
	}
	detail, found := h.deps.Get.Execute(id, application.MessageQuery{AfterSeq: summaryOnly}, h.deps.Now())
	if !found {
		web.RenderNotFound(h.deps.Renderer, h.deps.Bundle, w, r)
		return
	}
	page := web.NewPage(h.deps.Bundle, r, agentTitleKey, agentBodyClass, sessionScript, streamScript, typingScript, terminalScript).WithNav("")
	h.deps.Renderer.Render(w, http.StatusOK, agentTemplate, newAgentPageView(page, detail.Summary))
}

func agentModelName(s application.Summary, family string) string {
	if name := domain.ModelDisplayName(s.Model); name != s.Model {
		return name
	}
	return family
}

func newAgentPageView(page web.Page, s application.Summary) agentPageView {
	translate := page.T
	family := capitalize(s.ModelFamily)
	model := agentModelName(s, family)
	return agentPageView{
		Page:          page,
		ID:            s.ID,
		Avatar:        avatarLetter(family),
		FamilyClass:   familyClass(s.ModelFamily),
		Heading:       model + " · " + headingType(s),
		HeadingID:     s.Model,
		Subtitle:      joinNonEmpty(cmp.Or(s.Description, s.Title), s.Project),
		Status:        s.Status,
		StatusLabel:   translate(agentStatusKey(s.Status)),
		LabelRunning:  translate(keyStatusRunning),
		LabelFinished: translate(keyStatusFinished),
		TokenLabel:    translate(keyAgentTokens, page.Compact(s.Tokens.Total())),
		TokenTitle:    page.Num(s.Tokens.Total()),
		DurationLabel: page.Dur(s.Duration),
		ParentID:      s.ParentID,
	}
}
