package api

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const (
	keyAgentTokens        = "agent.tokens"
	keyStatusRunning      = "status.running"
	keyStatusFinished     = "status.finished"
	keyAgentStatusRunning = "agent.status.running"
	keyAgentStatusDone    = "agent.status.finished"
	keyTeamPrefix         = "team."
	columnSeparator       = " · "
	avatarFallback        = "?"
	famOther              = "fam-other"
)

var agentFamilyClasses = map[string]string{
	domain.FamilyOpus:   "fam-opus",
	domain.FamilySonnet: "fam-sonnet",
	domain.FamilyHaiku:  "fam-haiku",
	domain.FamilyFable:  "fam-fable",
	domain.FamilyMythos: "fam-mythos",
}

func familyClass(family string) string {
	if class, ok := agentFamilyClasses[strings.ToLower(strings.TrimSpace(family))]; ok {
		return class
	}
	return famOther
}

func agentStatusKey(status string) string {
	if status == string(domain.StatusRunning) {
		return keyAgentStatusRunning
	}
	return keyAgentStatusDone
}

func teamLabel(translate func(string, ...any) string, team string) string {
	key := keyTeamPrefix + team
	label := translate(key)
	if label == key {
		return team
	}
	return label
}

func headingType(s application.Summary) string {
	if s.AgentType != "" {
		return s.AgentType
	}
	return domain.TeamLead
}

func joinNonEmpty(values ...string) string {
	kept := make([]string, 0, len(values))
	for _, v := range values {
		if v != "" {
			kept = append(kept, v)
		}
	}
	return strings.Join(kept, columnSeparator)
}

func avatarLetter(family string) string {
	first, size := utf8.DecodeRuneInString(family)
	if size == 0 {
		return avatarFallback
	}
	return string(unicode.ToUpper(first))
}

func capitalize(s string) string {
	runes := []rune(s)
	if len(runes) == 0 {
		return s
	}
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}
