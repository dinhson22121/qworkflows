package web

import (
	"regexp"
	"strings"
)

const (
	shortCommitLength = 7
	unknownVersion    = "unknown"
	develVersion      = "(devel)"
)

var pseudoVersionCommit = regexp.MustCompile(`\d{14}-([0-9a-f]{12})`)

var buildVersion BuildVersion

type BuildVersion struct {
	Label string
	Title string
}

func SetBuildVersion(full string) {
	buildVersion = NewBuildVersion(full)
}

func NewBuildVersion(full string) BuildVersion {
	full = strings.TrimSpace(full)
	if full == "" || full == unknownVersion || full == develVersion {
		return BuildVersion{}
	}
	label := full
	if match := pseudoVersionCommit.FindStringSubmatch(full); match != nil {
		label = match[1][:shortCommitLength]
	}
	return BuildVersion{Label: label, Title: full}
}
