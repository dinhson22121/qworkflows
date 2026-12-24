package application

import (
	"sync"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type lockingRepo struct {
	mu     sync.RWMutex
	agents map[string]*domain.Agent
}

func newLockingRepo() *lockingRepo {
	return &lockingRepo{agents: map[string]*domain.Agent{}}
}

func (r *lockingRepo) Mutate(id string, create func() *domain.Agent, fn func(*domain.Agent)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	agent, ok := r.agents[id]
	if !ok {
		agent = create()
		r.agents[id] = agent
	}
	fn(agent)
}

func (r *lockingRepo) Get(id string) (*domain.Agent, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	agent, ok := r.agents[id]
	return agent, ok
}

func (r *lockingRepo) List() []*domain.Agent {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*domain.Agent, 0, len(r.agents))
	for _, agent := range r.agents {
		out = append(out, agent)
	}
	return out
}

func (r *lockingRepo) Each(visit func(*domain.Agent)) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, agent := range r.agents {
		visit(agent)
	}
}

type repoReadingLocator struct {
	repo *lockingRepo
}

func (l repoReadingLocator) Workspace(string) string {
	l.repo.List()
	return "/work/app"
}

func TestIngestResolvesTheWorkspaceOutsideTheRepositoryLock(t *testing.T) {
	repo := newLockingRepo()
	uc := IngestTranscript{
		Repo:       repo,
		Publisher:  &fakePublisher{},
		Now:        time.Now,
		Workspaces: repoReadingLocator{repo: repo},
	}
	source := domain.Source{Kind: domain.SourceMain, ProjectDir: "-p", SessionID: "s1"}
	done := make(chan struct{})

	go func() {
		uc.Execute(IngestInput{Source: source, Path: "/x.jsonl"})
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ingest blocked: the workspace was read while the repository lock was held")
	}
}
