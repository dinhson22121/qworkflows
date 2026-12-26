package domain

import (
	"cmp"
	"path"
	"time"
)

const (
	detachedHead   = "HEAD"
	syntheticModel = "<synthetic>"
)

func (a *Agent) ApplyMeta(meta SubagentMeta) {
	a.AgentType = Redact(plainText(meta.AgentType))
	a.Description = Redact(plainText(meta.Description))
	a.Finished = meta.Finished
	a.AdoptWorkspace(meta.Workspace)
	if meta.Model == "" {
		return
	}
	a.metaModel = meta.Model
	if !a.modelObserved {
		a.Model = meta.Model
	}
}

func (a *Agent) ApplyEntry(entry Entry) []Message {
	a.observeTimestamp(entry.Timestamp)
	a.observeContext(entry)
	a.applyUsage(entry)
	a.observeTurn(entry)
	a.observeTitle(entry)
	return a.applyBlocks(entry)
}

func (a *Agent) observeTimestamp(at time.Time) {
	if at.IsZero() {
		return
	}
	if a.FirstSeen.IsZero() || at.Before(a.FirstSeen) {
		a.FirstSeen = at
	}
	if at.After(a.LastActivity) {
		a.LastActivity = at
	}
}

func (a *Agent) observeContext(entry Entry) {
	if entry.Cwd != "" {
		a.Cwd = plainText(entry.Cwd)
		a.adoptProjectFromCwd(entry.Cwd)
	}
	if entry.GitBranch != "" {
		a.applyBranch(knownBranch(entry.GitBranch))
	}
	if entry.Model != "" && entry.Model != syntheticModel {
		a.Model = entry.Model
		a.modelObserved = true
	}
}

func (a *Agent) applyBranch(branch string) {
	if branch != a.Branch {
		a.Branch = Redact(plainText(branch))
	}
}

// Claude Code writes "HEAD" outside a git repository and on a detached checkout.
func knownBranch(name string) string {
	if name == detachedHead {
		return ""
	}
	return name
}

func (a *Agent) KnowsProject() bool { return a.projectFromCwd }

func (a *Agent) AdoptWorkspace(dir string) {
	if dir == "" {
		return
	}
	if a.Cwd == "" {
		a.Cwd = plainText(dir)
	}
	a.Project = plainText(path.Base(dir))
	a.projectFromCwd = true
}

func (a *Agent) AttachTo(parentID string) {
	a.Kind = KindSubagent
	a.ParentID = parentID
}

func (a *Agent) adoptProjectFromCwd(cwd string) {
	if a.projectFromCwd {
		return
	}
	a.Project = plainText(path.Base(cwd))
	a.projectFromCwd = true
}

func (a *Agent) applyUsage(entry Entry) {
	if entry.Usage == nil {
		return
	}
	a.hasUsage = true
	usage := *entry.Usage
	entry.Model = cmp.Or(entry.Model, a.Model)
	record := messageUsage{Model: entry.Model, Usage: usage, Fast: entry.Fast, At: entry.Timestamp}
	if entry.MessageID == "" {
		a.Tokens[entry.Model] = a.Tokens[entry.Model].Add(usage)
		a.unkeyedUsage = append(a.unkeyedUsage, record)
		return
	}
	if prev, seen := a.usageByMessage[entry.MessageID]; seen {
		a.Tokens[prev.Model] = a.Tokens[prev.Model].Sub(prev.Usage)
	}
	a.Tokens[entry.Model] = a.Tokens[entry.Model].Add(usage)
	a.usageByMessage[entry.MessageID] = record
}
