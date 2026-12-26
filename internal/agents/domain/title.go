package domain

import (
	"cmp"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxTitleRunes     = 80
	minTitleWords     = 3
	minTitleRunes     = 12
	humanOrigin       = "human"
	systemPrompt      = "system"
	rawTypeAITitle    = "ai-title"
	rawTypeRenamed    = "custom-title"
	rawTypeAttachment = "attachment"
	queuedCommand     = "queued_command"
	promptMode        = "prompt"
	titleCut          = "…"
	escapeCode        = "\x1b"
)

var (
	wrapperTag   = regexp.MustCompile(`<(system-reminder|pasted_content|task-notification|agent-message|teammate-message|(?:artifact|local-command|command|bash)-[a-z-]+|ide_[a-z_]+)\b[^>]*>`)
	imageMarker  = regexp.MustCompile(`\[Image[^\]\n]*\]`)
	slashCommand = regexp.MustCompile(`^/[a-z][\w:-]*(\s|$)`)
	terminalCode = regexp.MustCompile(`\x1b\[[0-9;?]*[@-~]`)
	noticeStarts = []string{interruptedPrefix, "[Usage limit", "[Earlier usage", "<", "Caveat:"}
)

type rawOrigin struct {
	Kind string `json:"kind"`
}

func typedByOwner(raw rawLine) bool {
	return !raw.IsMeta && !raw.IsCompactSummary && !raw.IsSidechain && raw.PromptSource != systemPrompt &&
		(raw.Origin == nil || raw.Origin.Kind == humanOrigin)
}

type rawAttachment struct {
	Type        string          `json:"type"`
	CommandMode string          `json:"commandMode"`
	Prompt      json.RawMessage `json:"prompt"`
	Origin      *rawOrigin      `json:"origin"`
	IsMeta      bool            `json:"isMeta"`
}

func queuedRequest(raw rawLine) string {
	queued := raw.Attachment
	if queued == nil || queued.Type != queuedCommand || queued.CommandMode != promptMode {
		return ""
	}
	raw.Origin, raw.IsMeta = queued.Origin, queued.IsMeta
	if !typedByOwner(raw) {
		return ""
	}
	return requestTitle(parseContent(queued.Prompt))
}

func requestTitle(blocks []Block) string {
	var texts []string
	for _, block := range blocks {
		if block.Kind == BlockToolResult {
			return ""
		}
		if block.Kind == BlockText {
			texts = append(texts, block.Text)
		}
	}
	text := strings.TrimSpace(imageMarker.ReplaceAllString(withoutWrappers(strings.Join(texts, "\n")), ""))
	isNotice := slices.ContainsFunc(noticeStarts, func(start string) bool { return strings.HasPrefix(text, start) })
	if isNotice || slashCommand.MatchString(text) {
		return ""
	}
	return titleLine(text)
}

func withoutWrappers(text string) string {
	for {
		found := wrapperTag.FindStringSubmatchIndex(text)
		if found == nil {
			return text
		}
		closing := "</" + text[found[2]:found[3]]
		rest := ""
		if at := strings.Index(text[found[1]:], closing); at >= 0 {
			_, rest, _ = strings.Cut(text[found[1]+at:], ">")
		}
		text = text[:found[0]] + rest
	}
}

func titleLine(text string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	line := Redact(strings.Join(strings.Fields(plainText(truncateRunes(first, redactSpanRunes))), " "))
	if utf8.RuneCountInString(line) <= MaxTitleRunes {
		return line
	}
	cut := truncateRunes(line, MaxTitleRunes)
	if space := strings.LastIndexByte(cut, ' '); space > 0 {
		return cut[:space] + titleCut
	}
	return truncateRunes(line, MaxTitleRunes-1) + titleCut
}

func plainText(text string) string {
	if strings.Contains(text, escapeCode) {
		text = terminalCode.ReplaceAllString(text, "")
	}
	return strings.Map(func(r rune) rune {
		if !unicode.IsSpace(r) && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)) {
			return -1
		}
		return r
	}, text)
}

func saysEnough(title string) bool {
	return len(strings.Fields(title)) >= minTitleWords && utf8.RuneCountInString(title) >= minTitleRunes
}

func (a *Agent) observeTitle(entry Entry) {
	if entry.SessionTitle != "" && (entry.Renamed || !a.renamed) {
		a.sessionTitle, a.renamed = entry.SessionTitle, entry.Renamed
	}
	if entry.Request == "" {
		return
	}
	if enough := saysEnough(entry.Request); enough || !a.requestSaysEnough {
		a.request, a.requestSaysEnough = entry.Request, enough
	}
}

func (a *Agent) Title() string {
	if a.Kind != KindLead {
		return ""
	}
	return cmp.Or(a.sessionTitle, a.request)
}
