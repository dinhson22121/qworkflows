package domain

import "time"

const (
	StatusPassed = "passed"
	StatusFailed = "failed"
	StatusError  = "error"
)

type SeverityCounts struct {
	Critical int
	Major    int
	Minor    int
	Info     int
}

type Run struct {
	ID        int64
	RepoName  string
	Branch    string
	TicketKey string
	Commit    string
	Trigger   string
	Status    string
	Error     string
	CreatedAt time.Time
	Findings  SeverityCounts
	CostUSD   float64
	Model     string
}

type Detail struct {
	Run
	GatePassed   *bool
	FindingCount int
}

func IsFinalStatus(status string) bool {
	switch status {
	case StatusPassed, StatusFailed, StatusError:
		return true
	default:
		return false
	}
}
