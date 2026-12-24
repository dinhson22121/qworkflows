package api

import (
	"encoding/json"
	"log"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/web"
)

const (
	keyPermAria         = "chat.perm.aria"
	keyPermNotice       = "chat.perm.notice"
	keyPermQuestion     = "chat.perm.question"
	keyPermAllow        = "chat.perm.allow"
	keyPermDeny         = "chat.perm.deny"
	keyQuestionAria     = "chat.question.aria"
	keyQuestionAnswer   = "chat.question.answer"
	keyQuestionSkip     = "chat.question.skip"
	keyQuestionOther    = "chat.question.other"
	keyQuestionHint     = "chat.question.placeholder"
	keyQuestionMulti    = "chat.question.multi"
	keyQuestionNotice   = "chat.question.notice"
	keyDetailShowFull   = "chat.detail.show_full"
	keyDetailMustExpand = "chat.detail.must_expand"
	keyDetailTruncated  = "chat.detail.truncated_warning"
	keyDetailDenied     = "chat.detail.truncated_denied"
	keyStreamClosed     = "chat.stream.closed"
	keyReplayCut        = "chat.replay.cut"
	keyReplayGap        = "chat.replay.gap"
	prefixDecision      = "chat.decision."
	prefixState         = "chat.state."
	prefixError         = "chat.error."
	prefixEvent         = "chat.event."
	prefixAuditOutcome  = "chat.audit.outcome."
	keyErrorGeneric     = "chat.error.generic"
	keyErrorNetwork     = "chat.error.network"
	keyLeadTitle        = "chat.page.lead_title"
	keyLeadProjectTitle = "chat.page.lead_project_title"
)

var (
	decisionNames = []string{
		string(domain.AuditAllow), string(domain.AuditDeny), string(domain.AuditAutoAllow),
		string(domain.AuditAutoDeny), string(domain.AuditTimeout), string(domain.AuditCancelled), string(domain.AuditDeliveryFailed),
		string(domain.AuditAnswered), string(domain.AuditSkipped), string(application.DisplayQuestionTimeout),
	}
	eventCodes = []string{application.CodeLineTooLarge, application.CodeLineTooLargeSkipped, application.StatusReady, application.StatusTurnComplete}
	leadStates = []string{
		string(domain.StateStarting), string(domain.StateIdle), string(domain.StateBusy),
		string(domain.StateWaitingApproval), string(domain.StateStopped),
	}
)

func chatLabelKeys() []string {
	keys := []string{keyPermAria, keyPermNotice, keyPermQuestion, keyPermAllow, keyPermDeny, keyQuestionAria, keyQuestionAnswer, keyQuestionSkip, keyQuestionOther, keyQuestionHint, keyQuestionMulti, keyQuestionNotice, keyDetailShowFull, keyDetailMustExpand, keyDetailTruncated, keyDetailDenied, keyStreamClosed, keyReplayCut, keyReplayGap, keyErrorGeneric, keyErrorNetwork, keyLeadTitle}
	keys = appendPrefixed(keys, prefixDecision, decisionNames)
	keys = appendPrefixed(keys, prefixState, leadStates)
	keys = appendPrefixed(keys, prefixError, errorCodes)
	return appendPrefixed(keys, prefixEvent, eventCodes)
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
