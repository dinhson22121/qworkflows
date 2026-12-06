package domain

import (
	"fmt"
	"time"
)

const (
	SourceQgate         = "qgate"
	titleFormat         = "Chấm %s · commit %s"
	titleNoCommitFormat = "Chấm %s"
	fallbackKeyFormat   = "qgate #%d"
)

type WorkItem struct {
	ID          int64
	Key         string
	Title       string
	Repo        string
	Branch      string
	Commit      string
	Status      string
	Steps       []Step
	CurrentStep string
	Failed      bool
	Error       string
	CostUSD     float64
	Model       string
	CreatedAt   time.Time
	Source      string
}

func workItemKey(r Run) string {
	if r.TicketKey != "" {
		return r.TicketKey
	}
	return fmt.Sprintf(fallbackKeyFormat, r.ID)
}

func workItemTitle(r Run) string {
	subject := r.TicketKey
	if subject == "" {
		subject = r.RepoName
	}
	if r.Commit == "" {
		return fmt.Sprintf(titleNoCommitFormat, subject)
	}
	return fmt.Sprintf(titleFormat, subject, r.Commit)
}
