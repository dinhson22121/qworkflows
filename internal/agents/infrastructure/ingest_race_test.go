package infrastructure

import (
	"fmt"
	"sync"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/agents/domain"
)

type discardPublisher struct{}

func (discardPublisher) Publish(application.Event) {}

func TestConcurrentBatchesOfOneFileKeepSequencesAndDropDuplicates(t *testing.T) {
	repo := NewMemoryRepository()
	uc := application.IngestTranscript{Repo: repo, Publisher: discardPublisher{}}
	source := domain.Source{Kind: domain.SourceMain, SessionID: "s1"}
	batch := func(from, to int) [][]byte {
		var lines [][]byte
		for i := from; i < to; i++ {
			lines = append(lines, fmt.Appendf(nil, `{"type":"assistant","message":{"id":"m%d","role":"assistant","content":[{"type":"text","text":"line %d"}]}}`, i, i))
		}
		return lines
	}

	var wg sync.WaitGroup
	for _, lines := range [][][]byte{batch(0, 100), batch(50, 150), batch(100, 200)} {
		wg.Go(func() { uc.Execute(application.IngestInput{Source: source, Lines: lines}) })
	}
	wg.Go(func() {
		for range 50 {
			repo.List()
		}
	})
	wg.Wait()

	agent, _ := repo.Get("s1")
	seen := map[string]bool{}
	for i, msg := range agent.Messages {
		if msg.Seq != agent.Messages[0].Seq+int64(i) || seen[msg.Text] {
			t.Fatalf("message %d: seq %d, text %q", i, msg.Seq, msg.Text)
		}
		seen[msg.Text] = true
	}
	if len(seen) != 200 {
		t.Fatalf("messages = %d, want 200", len(seen))
	}
}
