package domain

import (
	"slices"
	"strings"
)

var sensitiveKeyFragments = []string{
	"token", "secret", "password", "passwd", "apikey", "accesskey", "privatekey",
	"credential", "authorization", "cookie", "session",
}

var keySeparators = strings.NewReplacer("_", "", "-", "")

func isSensitiveKey(key string) bool {
	normalized := keySeparators.Replace(strings.ToLower(key))
	return slices.ContainsFunc(sensitiveKeyFragments, func(fragment string) bool {
		return strings.Contains(normalized, fragment)
	})
}
