package application

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type AgentDetail struct {
	Summary
	Messages  []domain.Message
	HasMore   bool
	NextAfter int64
}

type MessageQuery struct {
	AfterSeq int64
	Limit    int
	Tail     bool
}

type messagePage struct {
	messages  []domain.Message
	hasMore   bool
	nextAfter int64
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
	page := pageMessages(agent.Messages, query)
	return AgentDetail{
		Summary:   Summarize(agent, uc.Resolver, now),
		Messages:  page.messages,
		HasMore:   page.hasMore,
		NextAfter: page.nextAfter,
	}, true
}

func pageMessages(messages []domain.Message, query MessageQuery) messagePage {
	if query.Tail {
		return tailPage(messages, query.Limit)
	}
	return afterPage(messagesAfter(messages, query.AfterSeq), query.Limit, query.AfterSeq)
}

func afterPage(candidates []domain.Message, limit int, afterSeq int64) messagePage {
	page := firstMessages(candidates, limit)
	return messagePage{
		messages:  page,
		hasMore:   len(page) < len(candidates),
		nextAfter: cursorAfter(page, afterSeq),
	}
}

func tailPage(messages []domain.Message, limit int) messagePage {
	page := lastMessages(messages, limit)
	return messagePage{
		messages:  page,
		hasMore:   len(page) < len(messages),
		nextAfter: cursorAfter(page, 0),
	}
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

func firstMessages(messages []domain.Message, limit int) []domain.Message {
	if limit <= 0 || len(messages) <= limit {
		return messages
	}
	return messages[:limit]
}

func lastMessages(messages []domain.Message, limit int) []domain.Message {
	if limit <= 0 || len(messages) <= limit {
		return messages
	}
	return messages[len(messages)-limit:]
}

func cursorAfter(page []domain.Message, fallback int64) int64 {
	if len(page) == 0 {
		return fallback
	}
	return page[len(page)-1].Seq
}
