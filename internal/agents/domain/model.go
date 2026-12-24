package domain

import "strings"

const (
	FamilyOpus   = "opus"
	FamilySonnet = "sonnet"
	FamilyHaiku  = "haiku"
	FamilyFable  = "fable"
	FamilyMythos = "mythos"
	FamilyGemini = "gemini"
	FamilyOther  = "other"
)

var knownFamilies = []string{FamilyOpus, FamilySonnet, FamilyHaiku, FamilyFable, FamilyMythos, FamilyGemini}

func ModelFamily(model string) string {
	lowered := strings.ToLower(model)
	for _, family := range knownFamilies {
		if strings.Contains(lowered, family) {
			return family
		}
	}
	return FamilyOther
}
