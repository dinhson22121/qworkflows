package application

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type timedRepo struct {
	*fakeRepo
	held time.Duration
}

func (r *timedRepo) Mutate(id string, create func() *domain.Agent, fn func(*domain.Agent)) {
	start := time.Now()
	r.fakeRepo.Mutate(id, create, fn)
	r.held += time.Since(start)
}

func TestIngestTranscriptParsesAndRedactsOutsideTheRepositoryLock(t *testing.T) {
	repo := &timedRepo{fakeRepo: newFakeRepo()}
	uc := IngestTranscript{Repo: repo, Publisher: &fakePublisher{}}
	text := strings.Repeat("see /var/lib/mysql and run the tests again ", 200)
	lines := make([][]byte, 40)
	for i := range lines {
		lines[i] = fmt.Appendf(nil, `{"type":"assistant","message":{"id":"m%d","role":"assistant","content":[{"type":"text","text":%q}]}}`, i, text)
	}

	start := time.Now()
	uc.Execute(IngestInput{Source: domain.Source{Kind: domain.SourceMain, SessionID: testSessionID}, Lines: lines})
	total := time.Since(start)

	if repo.held > total/4 {
		t.Fatalf("lock held %v of %v", repo.held, total)
	}
	if agent, _ := repo.Get(testSessionID); len(agent.Messages) != len(lines) {
		t.Fatalf("messages = %d, want %d", len(agent.Messages), len(lines))
	}
}
