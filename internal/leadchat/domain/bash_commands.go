package domain

import (
	"slices"
	"strings"
)

type operandKind int

const (
	operandsNone operandKind = iota
	operandsText
	operandsNames
	operandsPaths
	operandsPattern
)

type readSpec struct {
	flags     map[string]bool
	valued    map[string]bool
	operands  operandKind
	needsFile bool
}

var (
	searchFlags  = toSet("-n", "-i", "-w", "-F", "-c", "-l", "-H", "-h")
	readCommands = map[string]readSpec{
		"ls":    {flags: toSet("-l", "-a", "-la", "-h", "-1"), operands: operandsPaths},
		"cat":   {flags: toSet("-n"), operands: operandsPaths, needsFile: true},
		"head":  {valued: toSet("-n", "-c"), operands: operandsPaths, needsFile: true},
		"tail":  {valued: toSet("-n", "-c"), operands: operandsPaths, needsFile: true},
		"wc":    {flags: toSet("-l", "-w", "-c"), operands: operandsPaths, needsFile: true},
		"grep":  {flags: searchFlags, operands: operandsPattern, needsFile: true},
		"rg":    {flags: searchFlags, operands: operandsPattern, needsFile: true},
		"echo":  {operands: operandsText},
		"pwd":   {operands: operandsNone},
		"which": {operands: operandsNames},
	}
)

func classifyReadCommand(fields []string, projectDir string) (Verdict, bool) {
	spec, known := readCommands[fields[0]]
	if !known {
		return Verdict{}, false
	}
	operands, ok := spec.parseOperands(fields[1:])
	if !ok {
		return ask(reasonBashAsk), true
	}
	if reason := spec.operandsReason(operands, projectDir); reason != "" {
		return ask(reason), true
	}
	return allow(reasonReadCmd), true
}

func (s readSpec) parseOperands(args []string) ([]string, bool) {
	var operands []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case s.valued[arg]:
			if i+1 >= len(args) || !isDigits(args[i+1]) {
				return nil, false
			}
			i++
		case s.flags[arg]:
		case strings.HasPrefix(arg, "-"):
			return nil, false
		default:
			operands = append(operands, arg)
		}
	}
	return operands, true
}

func (s readSpec) operandsReason(operands []string, projectDir string) string {
	switch s.operands {
	case operandsText:
		return ""
	case operandsNone:
		return reasonIf(len(operands) > 0)
	case operandsNames:
		return reasonIf(slices.ContainsFunc(operands, containsSlash))
	case operandsPattern:
		if len(operands) == 0 {
			return reasonBashAsk
		}
		return s.filesReason(operands[1:], projectDir)
	default:
		return s.filesReason(operands, projectDir)
	}
}

func (s readSpec) filesReason(files []string, projectDir string) string {
	if s.needsFile && len(files) == 0 {
		return reasonBashAsk
	}
	for _, file := range files {
		if reason := bashPathReason(file, projectDir, s.needsFile); reason != "" {
			return reason
		}
	}
	return ""
}

func reasonIf(condition bool) string {
	if condition {
		return reasonBashAsk
	}
	return ""
}

func containsSlash(text string) bool {
	return strings.Contains(text, "/")
}

func isDigits(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
