package application

import (
	"slices"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

type feedEvent struct {
	id    string
	entry FeedEntry
}

func buildFeed(all []agentsapp.Summary, now time.Time) []FeedEntry {
	cutoff := now.Add(-feedWindow)
	events := make([]feedEvent, 0, len(all))
	for _, agent := range filterAgents(all, func(agent agentsapp.Summary) bool { return !agent.LastActivity.Before(cutoff) }) {
		events = appendAgentEvents(events, agent)
	}
	slices.SortStableFunc(events, compareFeedEvents)
	events = events[:min(len(events), maxFeedEntries)]
	entries := make([]FeedEntry, 0, len(events))
	for _, event := range events {
		entries = append(entries, event.entry)
	}
	return entries
}

func appendAgentEvents(events []feedEvent, agent agentsapp.Summary) []feedEvent {
	text := firstNonEmpty(agent.Description, agent.Title, agent.AgentType, agent.Branch, agent.Project)
	events = append(events, feedEvent{
		id:    agent.ID,
		entry: FeedEntry{At: agent.FirstSeen, Type: agentType(agent), Kind: FeedStarted, Text: text},
	})
	if isFinished(agent) {
		events = append(events, feedEvent{
			id:    agent.ID,
			entry: FeedEntry{At: agent.LastActivity, Type: agentType(agent), Kind: FeedFinished, Text: text},
		})
	}
	return events
}

func compareFeedEvents(a, b feedEvent) int {
	if order := b.entry.At.Compare(a.entry.At); order != 0 {
		return order
	}
	return strings.Compare(a.id, b.id)
}
