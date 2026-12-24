package api

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

type sessionJSON struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Project    string    `json:"project"`
	Model      string    `json:"model"`
	State      string    `json:"state"`
	StartedAt  time.Time `json:"startedAt"`
	PendingIDs []string  `json:"pendingIds"`
}

type sessionDetailJSON struct {
	sessionJSON
	Dir string `json:"dir"`
}

type streamInfoJSON struct {
	sessionDetailJSON
	Missed bool `json:"missed"`
}

type terminalJSON struct {
	ID              string `json:"id"`
	Project         string `json:"project"`
	Model           string `json:"model"`
	Status          string `json:"status"`
	Type            string `json:"type"`
	DurationSeconds int64  `json:"durationSeconds"`
	Tokens          int64  `json:"tokens"`
}

type projectJSON struct {
	Name string `json:"name"`
}

type leadsResponse struct {
	Leads    []sessionJSON  `json:"leads"`
	Terminal []terminalJSON `json:"terminal"`
	Projects []projectJSON  `json:"projects"`
	Models   []string       `json:"models"`
}

type auditEntryJSON struct {
	At        time.Time `json:"at"`
	SessionID string    `json:"sessionId"`
	Project   string    `json:"project"`
	RequestID string    `json:"requestId"`
	Tool      string    `json:"tool"`
	Summary   string    `json:"summary"`
	Outcome   string    `json:"outcome"`
	By        string    `json:"by"`
}

type auditResponse struct {
	Entries []auditEntryJSON `json:"entries"`
	Partial bool             `json:"partial"`
}

type chatEventJSON struct {
	Seq             int64          `json:"seq"`
	Kind            string         `json:"kind"`
	Text            string         `json:"text"`
	ToolName        string         `json:"toolName"`
	ToolUseID       string         `json:"toolUseId"`
	RequestID       string         `json:"requestId"`
	Summary         string         `json:"summary"`
	Detail          string         `json:"detail"`
	DetailTruncated bool           `json:"detailTruncated"`
	Decision        string         `json:"decision"`
	IsError         bool           `json:"isError"`
	State           string         `json:"state"`
	Questions       []questionJSON `json:"questions,omitempty"`
}

type questionJSON struct {
	Question    string       `json:"question"`
	Header      string       `json:"header,omitempty"`
	Options     []optionJSON `json:"options"`
	MultiSelect bool         `json:"multiSelect"`
}

type optionJSON struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

func newSessionJSON(info application.SessionInfo) sessionJSON {
	return sessionJSON{
		Title:      info.Title,
		ID:         info.ID,
		Project:    info.Project,
		Model:      info.Model,
		State:      string(info.State),
		StartedAt:  info.StartedAt,
		PendingIDs: orEmpty(info.PendingIDs),
	}
}

func newSessionDetail(info application.SessionInfo) sessionDetailJSON {
	return sessionDetailJSON{sessionJSON: newSessionJSON(info), Dir: info.Dir}
}

func sessionsJSON(infos []application.SessionInfo) []sessionJSON {
	out := make([]sessionJSON, 0, len(infos))
	for _, info := range infos {
		out = append(out, newSessionJSON(info))
	}
	return out
}

func terminalsJSON(sessions []TerminalSession) []terminalJSON {
	out := make([]terminalJSON, 0, len(sessions))
	for _, s := range sessions {
		out = append(out, terminalJSON{
			ID:              s.ID,
			Project:         s.Project,
			Model:           s.Model,
			Status:          s.Status,
			Type:            s.Type,
			DurationSeconds: int64(s.Duration / time.Second),
			Tokens:          s.Tokens,
		})
	}
	return out
}

func projectsJSON(projects []domain.Project) []projectJSON {
	out := make([]projectJSON, 0, len(projects))
	for _, p := range projects {
		out = append(out, projectJSON{Name: p.Name})
	}
	return out
}

func auditJSON(entries []domain.AuditEntry, redact func(string) string) []auditEntryJSON {
	out := make([]auditEntryJSON, 0, len(entries))
	for _, e := range entries {
		out = append(out, auditEntryJSON{
			At:        e.At,
			SessionID: e.SessionID,
			Project:   e.Project,
			RequestID: e.RequestID,
			Tool:      e.Tool,
			Summary:   redact(e.Summary),
			Outcome:   string(e.Outcome),
			By:        e.By,
		})
	}
	return out
}
