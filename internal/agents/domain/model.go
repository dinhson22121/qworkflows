package domain

import "strings"

const (
	FamilyOpus   = "opus"
	FamilySonnet = "sonnet"
	FamilyHaiku  = "haiku"
	FamilyOther  = "other"
)

var knownFamilies = []string{FamilyOpus, FamilySonnet, FamilyHaiku}

func ModelFamily(model string) string {
	lowered := strings.ToLower(model)
	for _, family := range knownFamilies {
		if strings.Contains(lowered, family) {
			return family
		}
	}
	return FamilyOther
}
