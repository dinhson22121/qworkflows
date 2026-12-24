package infrastructure

import (
	"testing"

	"github.com/dinhson22121/qworkflows/internal/agents/application"
)

func TestSubscribeWithNoReplayCopiesNoHistory(t *testing.T) {
	broker := NewBroker(10, 10)
	_, _, cancelFirst := broker.Subscribe(0)
	defer cancelFirst()
	publishRange(broker, 1, 3)

	replay, _, cancel := broker.Subscribe(application.NoReplay)
	defer cancel()

	if len(replay) != 0 {
		t.Fatalf("replay = %d events, want none without a valid Last-Event-ID", len(replay))
	}
}
