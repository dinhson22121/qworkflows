package api

import (
	"encoding/json"
	"log"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	keyPermAria          = "chat.perm.aria"
	keyPermNotice        = "chat.perm.notice"
	keyPermQuestion      = "chat.perm.question"
	keyPermAllow         = "chat.perm.allow"
	keyPermDeny          = "chat.perm.deny"
	keyDetailShowFull    = "chat.detail.show_full"
	keyDetailMustExpand  = "chat.detail.must_expand"
	keyDetailTruncated   = "chat.detail.truncated_warning"
	keyDetailRedacted    = "chat.detail.redacted_warning"
	keyDetailDenied      = "chat.detail.truncated_denied"
	keyStreamClosed      = "chat.stream.closed"
	prefixDecision       = "chat.decision."
	prefixState          = "chat.state."
	prefixError          = "chat.error."
	prefixAuditOutcome   = "chat.audit.outcome."
	prefixTerminalStatus = "chat.terminal.status."
	keyErrorGeneric      = "chat.error.generic"
	keyErrorNetwork      = "chat.error.network"
)

var (
	decisionNames = []string{
		string(domain.AuditAllow), string(domain.AuditDeny), string(domain.AuditAutoAllow),
		string(domain.AuditAutoDeny), string(domain.AuditTimeout), string(domain.AuditCancelled),
	}
	leadStates = []string{
		string(domain.StateStarting), string(domain.StateIdle), string(domain.StateBusy),
		string(domain.StateWaitingApproval), string(domain.StateStopped),
	}
)

func chatLabelKeys() []string {
	keys := []string{keyPermAria, keyPermNotice, keyPermQuestion, keyPermAllow, keyPermDeny, keyDetailShowFull, keyDetailMustExpand, keyDetailTruncated, keyDetailRedacted, keyDetailDenied, keyStreamClosed, keyErrorGeneric, keyErrorNetwork}
	keys = appendPrefixed(keys, prefixDecision, decisionNames)
	keys = appendPrefixed(keys, prefixState, leadStates)
	return appendPrefixed(keys, prefixError, errorCodes)
}

func appendPrefixed(keys []string, prefix string, names []string) []string {
	for _, name := range names {
		keys = append(keys, prefix+name)
	}
	return keys
}

func chatLabelsJSON(page web.Page) string {
	labels := map[string]string{}
	for _, key := range chatLabelKeys() {
		labels[key] = page.T(key)
	}
	data, err := json.Marshal(labels)
	if err != nil {
		log.Printf("leadchat labels: %v", err)
		return "{}"
	}
	return string(data)
}
