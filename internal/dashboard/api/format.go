package api

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	famOpus         = "fam-opus"
	famSonnet       = "fam-sonnet"
	famHaiku        = "fam-haiku"
	famOther        = "fam-other"
	unknownGlyph    = "?"
	minPercent      = 0
	maxPercent      = 100
	agentPathPrefix = "/agents/"
	listSeparator   = ", "
	dotSeparator    = " · "
	atSeparator     = " @ "
)

var familyClasses = map[string]string{
	"opus":   famOpus,
	"sonnet": famSonnet,
	"haiku":  famHaiku,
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

func teamLabel(page web.Page, team string) string {
	if label := translated(page, keyTeamPrefix+team); label != "" {
		return label
	}
	return team
}

func sourceLabel(page web.Page, source string) string {
	if label := translated(page, keySourcePrefix+source); label != "" {
		return label
	}
	return source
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
