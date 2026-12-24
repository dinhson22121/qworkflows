package application

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type AgentDetail struct {
	Summary
	Messages           []domain.Message
	HasMore            bool
	NextAfter          int64
	HistoryUnavailable bool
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
	Repo   AgentRepository
	Loader TranscriptLoader
}

func (uc GetAgent) Execute(id string, query MessageQuery, now time.Time) (AgentDetail, bool) {
	agent, found := uc.Repo.Get(id)
	if !found {
		return AgentDetail{}, false
	}
	messages, complete := uc.history(agent, query)
	page := pageMessages(messages, query)
	return AgentDetail{
		Summary:            Summarize(agent, now),
		Messages:           page.messages,
		HasMore:            page.hasMore,
		NextAfter:          page.nextAfter,
		HistoryUnavailable: !complete,
	}, true
}

func (uc GetAgent) history(agent *domain.Agent, query MessageQuery) ([]domain.Message, bool) {
	upToDate := !query.Tail && query.AfterSeq >= agent.LastSeq()
	if !agent.MessagesCompacted || upToDate {
		return agent.Messages, true
	}
	if uc.Loader == nil {
		return agent.Messages, false
	}
	loaded, err := uc.Loader.LoadMessages(agent.Sandbox, agent.TranscriptPath)
	if err != nil {
		return agent.Messages, false
	}
	return alignSeq(loaded, agent.LastSeq()), true
}

func alignSeq(messages []domain.Message, lastSeq int64) []domain.Message {
	if len(messages) == 0 {
		return messages
	}
	shift := max(lastSeq-lastTerminatedSeq(messages), 0)
	aligned := make([]domain.Message, len(messages))
	for i, msg := range messages {
		msg.Seq += shift
		aligned[i] = msg
	}
	return aligned
}

func lastTerminatedSeq(messages []domain.Message) int64 {
	for i := len(messages) - 1; i >= 0; i-- {
		if !messages[i].Unterminated {
			return messages[i].Seq
		}
	}
	return 0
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
