package application

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type IngestInput struct {
	Source domain.Source
	Path   string
	Lines  [][]byte
	Reset  bool
}

type IngestTranscript struct {
	Repo         AgentRepository
	Publisher    EventPublisher
	Resolver     domain.TeamResolver
	Now          func() time.Time
	CompactAfter time.Duration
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
	uc.Repo.Mutate(id,
		func() *domain.Agent {
			created = true
			return domain.NewAgent(in.Source)
		},
		func(agent *domain.Agent) {
			batch = applyInput(agent, in)
			changed = created || in.Reset || batch.parsed > 0
			if uc.shouldCompact(agent) {
				agent.CompactMessages()
				batch.messages = nil
			}
			if changed {
				summary = snapshotOf(agent, uc.Resolver, uc.Now)
			}
		},
	)
	publishTranscript(uc.Publisher, id, changed, batch, summary)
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

func applyInput(agent *domain.Agent, in IngestInput) appliedBatch {
	if in.Path != "" {
		agent.TranscriptPath = in.Path
	}
	before := agent.TotalTokens()
	if in.Reset {
		agent.ResetTranscript()
	}
	batch := applyLines(agent, in.Lines)
	batch.tokensChanged = agent.TotalTokens() != before
	return batch
}

func (uc IngestTranscript) shouldCompact(agent *domain.Agent) bool {
	if uc.CompactAfter <= 0 || agent.TranscriptPath == "" || agent.LastActivity.IsZero() {
		return false
	}
	now := nowOf(uc.Now)
	return agent.Status(now) == domain.StatusFinished && now.Sub(agent.LastActivity) > uc.CompactAfter
}

func nowOf(fn func() time.Time) time.Time {
	if fn != nil {
		return fn()
	}
	return time.Now()
}

func applyLines(agent *domain.Agent, lines [][]byte) appliedBatch {
	var batch appliedBatch
	for _, line := range lines {
		entry, ok := domain.ParseEntry(line)
		if !ok {
			continue
		}
		batch.parsed++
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
