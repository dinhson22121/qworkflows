package domain

import (
	"regexp"
	"strings"
)

const (
	bashTool       = "Bash"
	reasonBashNone = "empty command"
	reasonReadCmd  = "read-only command"
	reasonBashAsk  = "command requires approval"
	reasonOutbound = "outbound command requires approval"
	shellMetachars = ";&|<>$`\\\n\r(){}!*?~'\""
)

var (
	readOnlyCommands       = toSet("ls", "pwd", "cat", "head", "tail", "wc", "grep", "rg", "echo", "which", "git")
	readOnlyGitSubcommands = toSet("status", "diff", "log", "show", "rev-parse", "ls-files", "branch")
	readOnlyBranchFlags    = toSet("-a", "-r", "--list")
	riskyFlagPrefixes      = []string{"--output", "--pre", "--ext-diff", "--textconv"}
	outboundPattern        = regexp.MustCompile(`\b(git\s+push|curl|wget|ssh|scp|nc|npm\s+publish|docker\s+push|pip\s+upload)\b`)
)

func classifyBash(input map[string]any, projectDir string) Verdict {
	command, _ := input["command"].(string)
	command = strings.TrimSpace(command)
	switch {
	case command == "":
		return deny(reasonBashNone)
	case isReadOnlyCommand(command, projectDir):
		return allow(reasonReadCmd)
	case outboundPattern.MatchString(command):
		return ask(reasonOutbound)
	default:
		return ask(reasonBashAsk)
	}
}

func isReadOnlyCommand(command, projectDir string) bool {
	if strings.ContainsAny(command, shellMetachars) {
		return false
	}
	fields := strings.Fields(command)
	name, args := fields[0], fields[1:]
	if !readOnlyCommands[name] {
		return false
	}
	if name == "git" {
		return isReadOnlyGit(args) && argsSafe(args[1:], projectDir)
	}
	return argsSafe(args, projectDir)
}

func isReadOnlyGit(args []string) bool {
	if len(args) == 0 || !readOnlyGitSubcommands[args[0]] {
		return false
	}
	if args[0] != "branch" {
		return true
	}
	for _, arg := range args[1:] {
		if !readOnlyBranchFlags[arg] {
			return false
		}
	}
	return true
}

func argsSafe(args []string, projectDir string) bool {
	for _, arg := range args {
		if !argSafe(arg, projectDir) {
			return false
		}
	}
	return true
}

func argSafe(arg, projectDir string) bool {
	if strings.HasPrefix(arg, "-") {
		return !strings.Contains(arg, "/") && !hasRiskyPrefix(arg)
	}
	if strings.HasPrefix(arg, "/") || strings.Contains(arg, "..") {
		return false
	}
	return insideProject(arg, projectDir)
}

func hasRiskyPrefix(arg string) bool {
	for _, prefix := range riskyFlagPrefixes {
		if strings.HasPrefix(arg, prefix) {
			return true
		}
	}
	return false
}
