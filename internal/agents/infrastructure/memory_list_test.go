package infrastructure

import (
	"fmt"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

const (
	benchAgents   = 200
	benchMessages = 2000
)

func seedBenchRepo(agents, messages int) *MemoryRepository {
	repo := NewMemoryRepository()
	for i := range agents {
		id := fmt.Sprintf("agent-%03d", i)
		for j := range messages {
			entry := domain.Entry{
				Role:   domain.RoleUser,
				Blocks: []domain.Block{{Kind: domain.BlockText, Text: fmt.Sprintf("message %d", j)}},
			}
			repo.Mutate(id, newLeadFactory(id), func(agent *domain.Agent) {
				agent.ApplyEntry(entry)
			})
		}
	}
	return repo
}

func TestMemoryRepositoryListOmitsMessagesAndKeepsSummaryState(t *testing.T) {
	repo := NewMemoryRepository()
	repo.Mutate("a", newLeadFactory("a"), func(agent *domain.Agent) {
		agent.ApplyEntry(domain.Entry{Role: domain.RoleUser, Blocks: []domain.Block{{Kind: domain.BlockText, Text: "hello"}}})
		agent.ApplyEntry(domain.Entry{Role: domain.RoleAssistant, MessageID: "m1", Model: "claude-opus-5-5", Usage: &domain.TokenUsage{Output: 7}})
	})

	listed := repo.List()

	if len(listed) != 1 || len(listed[0].Messages) != 0 {
		t.Fatalf("List() = %+v, want one agent without messages", listed)
	}
	if got := listed[0].TotalTokens().Output; got != 7 {
		t.Fatalf("listed output tokens = %d, want 7", got)
	}
	stored, _ := repo.Get("a")
	if len(stored.Messages) != 1 {
		t.Fatalf("stored messages = %d, want 1", len(stored.Messages))
	}
}

func BenchmarkMemoryRepositoryList(b *testing.B) {
	repo := seedBenchRepo(benchAgents, benchMessages)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = repo.List()
	}
}
