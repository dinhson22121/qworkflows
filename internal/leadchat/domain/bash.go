package domain

import (
	"regexp"
	"strings"
	"unicode"
)

const (
	bashTool       = "Bash"
	reasonBashNone = "empty command"
	reasonReadCmd  = "read-only command"
	reasonBashAsk  = "command requires approval"
	reasonOutbound = "outbound command requires approval"
	shellMetachars = ";&|<>$`\\(){}!*?~'\"[]"
)

var outboundPattern = regexp.MustCompile(`\b(git\s+push|curl|wget|ssh|scp|nc|npm\s+publish|docker\s+push|pip\s+upload)\b`)

func classifyBash(input map[string]any, projectDir string) Verdict {
	command, _ := input["command"].(string)
	if strings.IndexFunc(command, isUnsafeSeparator) >= 0 {
		return ask(reasonBashAsk)
	}
	command = strings.TrimSpace(command)
	if command == "" {
		return deny(reasonBashNone)
	}
	if !strings.ContainsAny(command, shellMetachars) {
		if verdict, known := classifyReadCommand(strings.Fields(command), projectDir); known {
			return verdict
		}
	}
	if outboundPattern.MatchString(command) {
		return ask(reasonOutbound)
	}
	return ask(reasonBashAsk)
}

func isUnsafeSeparator(r rune) bool {
	return r != ' ' && r != '\t' && (unicode.IsSpace(r) || unicode.IsControl(r))
}
