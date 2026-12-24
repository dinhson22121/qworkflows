package application

import "time"

const (
	maxGraphNodes        = 12
	maxGraphLeads        = 4
	graphWindow          = 15 * time.Minute
	maxFeedEntries       = 12
	feedWindow           = 24 * time.Hour
	maxConsoleLines      = 6
	companionRecentSpan  = 10 * time.Minute
	companionVariants    = 3
	companionFailureSpan = time.Minute
)
