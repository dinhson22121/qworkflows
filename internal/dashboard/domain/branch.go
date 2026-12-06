package domain

import (
	"fmt"
	"regexp"
	"strings"
)

const maxBranchLength = 200

var branchRegexp = regexp.MustCompile(fmt.Sprintf(`^[A-Za-z0-9._/-]{1,%d}$`, maxBranchLength))

func ValidBranch(branch string) bool {
	return branchRegexp.MatchString(branch) &&
		!strings.HasPrefix(branch, "-") &&
		!strings.Contains(branch, "..")
}
