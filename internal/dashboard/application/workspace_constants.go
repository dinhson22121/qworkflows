package application

import (
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

const (
	maxGraphNodes   = 12
	maxGraphLeads   = 4
	graphWindow     = agentsapp.FinishedSubagentLinger
	maxFeedEntries  = 12
	feedWindow      = 24 * time.Hour
	maxConsoleLines = 6
)
