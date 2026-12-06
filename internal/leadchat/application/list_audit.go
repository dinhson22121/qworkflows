package application

import "github.com/dinhson22121/qworkflows/internal/leadchat/domain"

const (
	minAuditLimit = 1
	maxAuditLimit = 200
)

type ListAudit struct {
	Sessions *Sessions
}

func (c ListAudit) Execute(limit int) []domain.AuditEntry {
	entries, err := c.Sessions.audit.Recent(min(max(limit, minAuditLimit), maxAuditLimit))
	if err != nil {
		return []domain.AuditEntry{}
	}
	return entries
}
