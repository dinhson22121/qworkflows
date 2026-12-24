package api

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/application"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	famOpus          = "fam-opus"
	famSonnet        = "fam-sonnet"
	famHaiku         = "fam-haiku"
	famFable         = "fam-fable"
	famMythos        = "fam-mythos"
	famGemini        = "fam-gemini"
	famOther         = "fam-other"
	unknownGlyph     = "?"
	minPercent       = 0
	maxPercent       = 100
	agentPathPrefix  = "/agents/"
	dotSeparator     = " · "
	sourceSeparator  = " + "
	approxSign       = "≈"
	keyCostUnknown   = "cost.unknown"
	atSeparator      = " @ "
	keyModelStarting = "model.starting"
)

var familyClasses = map[string]string{
	"opus":   famOpus,
	"sonnet": famSonnet,
	"haiku":  famHaiku,
	"fable":  famFable,
	"mythos": famMythos,
	"gemini": famGemini,
}

func familyClass(family string) string {
	if class, ok := familyClasses[strings.ToLower(strings.TrimSpace(family))]; ok {
		return class
	}
	return famOther
}

func familyLabel(family string) string {
	runes := []rune(strings.ToLower(strings.TrimSpace(family)))
	if len(runes) == 0 {
		return ""
	}
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func agentModelLabel(page web.Page, model, family string) string {
	if strings.TrimSpace(model) == "" && isUnsetFamily(family) {
		return page.T(keyModelStarting)
	}
	if name := agentsapp.ModelDisplayName(model); name != model {
		return name
	}
	return firstNonEmpty(familyLabel(family), model)
}

func isUnsetFamily(family string) bool {
	trimmed := strings.ToLower(strings.TrimSpace(family))
	return trimmed == "" || trimmed == agentsapp.FamilyOther
}

func initialOf(family string) string {
	label := familyLabel(family)
	if label == "" {
		return unknownGlyph
	}
	r, _ := utf8.DecodeRuneInString(label)
	return string(r)
}

func pctClass(percent int) string {
	return fmt.Sprintf("pct-%d", min(max(percent, minPercent), maxPercent))
}

func translated(page web.Page, key string) string {
	value := page.T(key)
	if value == key {
		return ""
	}
	return value
}

const (
	agentTypeSelf    = "self"
	agentTypeGeneral = "general-purpose"
)

func typeLabel(page web.Page, agentType string) string {
	if agentType == agentTypeSelf {
		agentType = agentTypeGeneral
	}
	if label := translated(page, keyTypePrefix+agentType); label != "" {
		return label
	}
	return agentType
}

type activityView struct {
	Label  string
	Detail string
	Class  string
	Since  string
	Age    string
}

func activityOf(page web.Page, activity application.Activity, now time.Time) activityView {
	view := activityView{
		Label:  page.T(keyActivityPrefix + activity.Kind),
		Detail: activity.Detail,
		Class:  "act-" + activity.Kind,
	}
	if !activity.Since.IsZero() {
		view.Since = sinceMillis(activity.Since)
		view.Age = page.Dur(now.Sub(activity.Since))
	}
	return view
}

func sinceMillis(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return strconv.FormatInt(at.UnixMilli(), 10)
}

func sourceLabel(page web.Page, source string) string {
	if label := translated(page, keySourcePrefix+source); label != "" {
		return label
	}
	return source
}

func sourceLabels(page web.Page, sources []string) string {
	labels := make([]string, 0, len(sources))
	for _, source := range sources {
		labels = append(labels, sourceLabel(page, source))
	}
	return strings.Join(labels, sourceSeparator)
}

func costLabel(page web.Page, tokens int64, cost float64) string {
	if tokens > 0 && cost == 0 {
		return page.T(keyCostUnknown)
	}
	return page.Money(cost)
}

func approxCost(page web.Page, tokens int64, cost float64) string {
	if tokens > 0 && cost == 0 {
		return page.T(keyCostUnknown)
	}
	return approxSign + page.Money(cost)
}

func joinNonEmpty(separator string, parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, separator)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func agentHref(id string) string {
	return agentPathPrefix + url.PathEscape(id)
}
