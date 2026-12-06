package application

const (
	leadType          = "lead"
	placeWorktree     = "worktree"
	placeDirectory    = "directory"
	placeMount        = "mount"
	qgateType         = "qgate"
	maxInspectedCards = 10
	weekWindowDays    = 7
	groupKeySeparator = "|"
)

var defaultTeams = []string{"lead", "dev", "qa", "ba", "design", "research", "qgate", "other"}
