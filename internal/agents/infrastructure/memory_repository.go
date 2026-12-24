package infrastructure

import (
	"sync"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

var _ application.AgentRepository = (*MemoryRepository)(nil)

type MemoryRepository struct {
	mu     sync.RWMutex
	agents map[string]*domain.Agent
}

func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{agents: map[string]*domain.Agent{}}
}

func (r *MemoryRepository) Mutate(id string, create func() *domain.Agent, fn func(*domain.Agent)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	agent, ok := r.agents[id]
	if !ok {
		agent = create()
		r.agents[id] = agent
	}
	fn(agent)
}

func (r *MemoryRepository) Get(id string) (*domain.Agent, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	agent, ok := r.agents[id]
	if !ok {
		return nil, false
	}
	return agent.Clone(), true
}

func (r *MemoryRepository) List() []*domain.Agent {
	r.mu.RLock()
	defer r.mu.RUnlock()
	agents := make([]*domain.Agent, 0, len(r.agents))
	for _, agent := range r.agents {
		agents = append(agents, agent.CloneWithoutMessages())
	}
	return agents
}

func (r *MemoryRepository) Each(visit func(*domain.Agent)) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, agent := range r.agents {
		visit(agent)
	}
}
