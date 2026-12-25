package application

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type IngestInput struct {
	Source      domain.Source
	Path        string
	Lines       [][]byte
	Reset       bool
	More        bool
	CompactOnly bool
}

type IngestTranscript struct {
	Repo         AgentRepository
	Publisher    EventPublisher
	Now          func() time.Time
	CompactAfter time.Duration
	Workspaces   WorkspaceLocator
}

type appliedBatch struct {
	parsed        int
	messages      []domain.Message
	tokensChanged bool
}

func (uc IngestTranscript) Execute(in IngestInput) {
	if !isTranscriptSource(in.Source) {
		return
	}
	id := transcriptAgentID(in.Source)
	var created, changed bool
	var batch appliedBatch
	var summary Summary
	workspace := uc.workspaceOf(id)
	entries := parseLines(in.Lines, in.CompactOnly)
	uc.Repo.Mutate(id,
		func() *domain.Agent {
			created = true
			return domain.NewAgent(in.Source)
		},
		func(agent *domain.Agent) {
			uc.locateProject(agent, workspace)
			batch = applyInput(agent, in, entries)
			changed = created || in.Reset || batch.parsed > 0
			if !in.More && (in.CompactOnly || uc.shouldCompact(agent)) {
				agent.CompactMessages()
				batch.messages = nil
			}
			if changed {
				summary = snapshotOf(agent, uc.Now)
			}
		},
	)
	publishTranscript(uc.Publisher, id, changed, batch, summary)
}

func (uc IngestTranscript) workspaceOf(id string) string {
	if uc.Workspaces == nil {
		return ""
	}
	return uc.Workspaces.Workspace(id)
}

func (uc IngestTranscript) locateProject(agent *domain.Agent, workspace string) {
	if uc.Workspaces != nil && !agent.KnowsProject() {
		agent.AdoptWorkspace(workspace)
	}
}

func isTranscriptSource(source domain.Source) bool {
	return source.Kind == domain.SourceMain || source.Kind == domain.SourceSubagent
}

func transcriptAgentID(source domain.Source) string {
	if source.Kind == domain.SourceMain {
		return source.SessionID
	}
	return source.AgentID
}

func applyInput(agent *domain.Agent, in IngestInput, entries []domain.Entry) appliedBatch {
	if in.Path != "" {
		agent.TranscriptPath = in.Path
	}
	before := agent.TotalTokens()
	if in.Reset {
		agent.ResetTranscript()
	}
	batch := applyEntries(agent, entries)
	batch.tokensChanged = agent.TotalTokens() != before
	return batch
}

func (uc IngestTranscript) shouldCompact(agent *domain.Agent) bool {
	if uc.CompactAfter <= 0 || agent.TranscriptPath == "" || agent.LastActivity.IsZero() {
		return false
	}
	now := nowFrom(uc.Now)
	return agent.Status(now) == domain.StatusFinished && now.Sub(agent.LastActivity) > uc.CompactAfter
}

func parseLines(lines [][]byte, compactOnly bool) []domain.Entry {
	entries := make([]domain.Entry, 0, len(lines))
	parse := domain.ParseEntry
	if compactOnly {
		parse = domain.ParseEntrySummary
	}
	for _, line := range lines {
		if entry, ok := parse(line); ok {
			entries = append(entries, entry)
		}
	}
	return entries
}

func applyEntries(agent *domain.Agent, entries []domain.Entry) appliedBatch {
	batch := appliedBatch{parsed: len(entries)}
	for _, entry := range entries {
		batch.messages = append(batch.messages, agent.ApplyEntry(entry)...)
	}
	return batch
}

func publishTranscript(publisher EventPublisher, id string, changed bool, batch appliedBatch, summary Summary) {
	if changed {
		publisher.Publish(Event{Kind: EventAgentChanged, AgentID: id, Summary: &summary})
	}
	for _, msg := range batch.messages {
		publisher.Publish(Event{Kind: EventMessage, AgentID: id, Message: &msg})
	}
	if batch.tokensChanged {
		publisher.Publish(Event{Kind: EventTokens, AgentID: id, Summary: &summary})
	}
}
