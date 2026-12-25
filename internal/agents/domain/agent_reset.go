package domain

import (
	"crypto/sha256"
	"time"
)

func (a *Agent) ResetTranscript() {
	a.Epoch++
	a.Messages = nil
	a.MessagesCompacted = false
	a.Tokens = map[string]TokenUsage{}
	a.usageByMessage = map[string]messageUsage{}
	a.unkeyedUsage = nil
	a.seenBlocks = map[[sha256.Size]byte]struct{}{}
	a.hasUsage = false
	a.FirstSeen = time.Time{}
	a.LastActivity = time.Time{}
	a.LastFailureAt = time.Time{}
	a.Model = a.metaModel
	a.modelObserved = false
	a.pending = nil
	a.turn = turnUnknown
	a.sessionTitle, a.renamed = "", false
	a.request, a.requestSaysEnough = "", false
}
