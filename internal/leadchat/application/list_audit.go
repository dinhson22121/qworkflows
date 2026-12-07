package application

import "github.com/dinhson22121/qworkflows/internal/leadchat/domain"

const (
	minAuditLimit = 1
	maxAuditLimit = 200
)

type AuditPage struct {
	Entries []domain.AuditEntry
	Partial bool
}

type ListAudit struct {
	Sessions *Sessions
}

func (c ListAudit) Execute(user string, limit int) AuditPage {
	user = normaliseUser(user)
	clamped := min(max(limit, minAuditLimit), maxAuditLimit)
	entries, partial, err := c.Sessions.audit.RecentFor(user, clamped)
	if err != nil {
		return AuditPage{Entries: []domain.AuditEntry{}, Partial: true}
	}
	return AuditPage{Entries: ownedEntries(entries, user, clamped), Partial: partial}
}

func ownedEntries(entries []domain.AuditEntry, user string, limit int) []domain.AuditEntry {
	owned := make([]domain.AuditEntry, 0, min(len(entries), limit))
	for _, entry := range entries {
		if len(owned) == limit {
			break
		}
		if sameUser(user, normaliseUser(entry.User)) {
			owned = append(owned, entry)
		}
	}
	return owned
}
