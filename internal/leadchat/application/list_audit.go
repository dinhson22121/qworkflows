package application

import "github.com/dinhson22121/qworkflows/internal/leadchat/domain"

const (
	minAuditLimit = 1
	maxAuditLimit = 200
)

type ListAudit struct {
	Sessions *Sessions
}

func (c ListAudit) Execute(user string, limit int) []domain.AuditEntry {
	entries, err := c.Sessions.audit.Recent(maxAuditLimit)
	if err != nil {
		return []domain.AuditEntry{}
	}
	return ownedEntries(entries, user, min(max(limit, minAuditLimit), maxAuditLimit))
}

func ownedEntries(entries []domain.AuditEntry, user string, limit int) []domain.AuditEntry {
	owned := make([]domain.AuditEntry, 0, min(len(entries), limit))
	for _, entry := range entries {
		if len(owned) == limit {
			break
		}
		if sameUser(user, entry.User) {
			owned = append(owned, entry)
		}
	}
	return owned
}
