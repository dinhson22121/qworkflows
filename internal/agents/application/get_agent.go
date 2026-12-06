package application

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type AgentDetail struct {
	Summary
	Messages []domain.Message
}

type MessageQuery struct {
	AfterSeq int64
	Limit    int
}

type GetAgent struct {
	Repo     AgentRepository
	Resolver domain.TeamResolver
}

func (uc GetAgent) Execute(id string, query MessageQuery, now time.Time) (AgentDetail, bool) {
	agent, found := uc.Repo.Get(id)
	if !found {
		return AgentDetail{}, false
	}
	return AgentDetail{
		Summary:  Summarize(agent, uc.Resolver, now),
		Messages: latestMessages(messagesAfter(agent.Messages, query.AfterSeq), query.Limit),
	}, true
}

func messagesAfter(messages []domain.Message, afterSeq int64) []domain.Message {
	result := make([]domain.Message, 0, len(messages))
	for _, msg := range messages {
		if msg.Seq > afterSeq {
			result = append(result, msg)
		}
	}
	return result
}

func latestMessages(messages []domain.Message, limit int) []domain.Message {
	if limit <= 0 || len(messages) <= limit {
		return messages
	}
	return messages[len(messages)-limit:]
}
