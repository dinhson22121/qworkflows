package application

const (
	leadType          = "lead"
	placeWorktree     = "worktree"
	placeDirectory    = "directory"
	maxInspectedCards = 10
	maxBranchLookups  = 10
	weekWindowDays    = 7
	groupKeySeparator = "|"
	sessionKeyPrefix  = "session|"
)

var defaultTeams = []string{"lead", "dev", "qa", "ba", "design", "research", "other"}
