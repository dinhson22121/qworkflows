package infrastructure

import (
	"fmt"
	"sync"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

func newLeadFactory(id string) func() *domain.Agent {
	return func() *domain.Agent {
		return domain.NewLead(id, "-proj")
	}
}

func TestMemoryRepositoryMutateCreatesMissingAgentThenApplies(t *testing.T) {
	repo := NewMemoryRepository()

	repo.Mutate("a", newLeadFactory("a"), func(agent *domain.Agent) {
		agent.Model = "claude-opus-5-5"
	})

	got, ok := repo.Get("a")
	if !ok || got.Model != "claude-opus-5-5" {
		t.Fatalf("Get() = %+v, %v; want created agent with model", got, ok)
	}
}

func TestMemoryRepositoryMutateSkipsCreateForExistingAgent(t *testing.T) {
	repo := NewMemoryRepository()
	repo.Mutate("a", newLeadFactory("a"), func(*domain.Agent) {})
	created := 0

	repo.Mutate("a", func() *domain.Agent {
		created++
		return domain.NewLead("a", "-proj")
	}, func(agent *domain.Agent) {
		agent.Description = "updated"
	})

	got, _ := repo.Get("a")
	if created != 0 || got.Description != "updated" {
		t.Fatalf("created = %d, description = %q; want no create and updated description", created, got.Description)
	}
}

func TestMemoryRepositoryGetReturnsClone(t *testing.T) {
	repo := NewMemoryRepository()
	repo.Mutate("a", newLeadFactory("a"), func(agent *domain.Agent) {
		agent.Description = "original"
	})

	got, _ := repo.Get("a")
	got.Description = "changed"

	again, _ := repo.Get("a")
	if again.Description != "original" {
		t.Fatalf("stored description = %q, want original", again.Description)
	}
}

func TestMemoryRepositoryGetMissingReturnsFalse(t *testing.T) {
	repo := NewMemoryRepository()

	got, ok := repo.Get("missing")

	if ok || got != nil {
		t.Fatalf("Get() = %v, %v; want nil, false", got, ok)
	}
}

func TestMemoryRepositoryDeleteRemovesAgent(t *testing.T) {
	repo := NewMemoryRepository()
	repo.Mutate("a", newLeadFactory("a"), func(*domain.Agent) {})

	repo.Delete("a")

	if _, ok := repo.Get("a"); ok {
		t.Fatal("Get() after Delete() found agent")
	}
}

func TestMemoryRepositoryListReturnsClonesOfAllAgents(t *testing.T) {
	repo := NewMemoryRepository()
	for _, id := range []string{"a", "b", "c"} {
		repo.Mutate(id, newLeadFactory(id), func(*domain.Agent) {})
	}

	listed := repo.List()
	listed[0].Description = "mutated"

	if len(listed) != 3 {
		t.Fatalf("List() len = %d, want 3", len(listed))
	}
	for _, agent := range repo.List() {
		if agent.Description == "mutated" {
			t.Fatal("List() returned shared agent instances")
		}
	}
}

func TestMemoryRepositoryConcurrentMutationsAreSafe(t *testing.T) {
	repo := NewMemoryRepository()
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			id := fmt.Sprintf("agent-%d", n%5)
			repo.Mutate(id, newLeadFactory(id), func(agent *domain.Agent) {
				agent.Description = id
			})
			repo.Get(id)
			repo.List()
		}(i)
	}
	wg.Wait()

	if got := len(repo.List()); got != 5 {
		t.Fatalf("List() len = %d, want 5", got)
	}
}
