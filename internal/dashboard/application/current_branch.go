package application

import (
	"context"
	"slices"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

// Sandbox paths belong to the container, so git never runs for them.
func withCurrentBranches(ctx context.Context, branches BranchInspector, all []agentsapp.Summary) []agentsapp.Summary {
	resolved := slices.Clone(all)
	indexByID := make(map[string]int, len(all))
	for index, agent := range all {
		indexByID[agent.ID] = index
	}
	byCwd := make(map[string]string)
	for index, agent := range all {
		if !isRunning(agent) || agent.Branch != "" || agent.Sandbox != "" {
			continue
		}
		owner := index
		if lead, ok := indexByID[agent.ParentID]; ok {
			owner = lead
		}
		if resolved[owner].Branch != "" {
			continue
		}
		cwd := resolved[owner].Cwd
		branch, seen := byCwd[cwd]
		if !seen && len(byCwd) < maxBranchLookups {
			branch = branches.CurrentBranch(ctx, cwd)
			byCwd[cwd] = branch
		}
		resolved[owner].Branch = branch
	}
	return resolved
}
