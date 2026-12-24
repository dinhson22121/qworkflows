package domain

import "time"

func (a *Agent) ResetTranscript() {
	a.Epoch++
	a.Messages = nil
	a.MessagesCompacted = false
	a.Tokens = map[string]TokenUsage{}
	a.usageByMessage = map[string]messageUsage{}
	a.unkeyedUsage = nil
	a.seenBlocks = map[string]struct{}{}
	a.hasUsage = false
	a.FirstSeen = time.Time{}
	a.LastActivity = time.Time{}
	a.Model = a.metaModel
	a.modelObserved = false
	a.pending = nil
	a.turn = turnUnknown
}
