package infrastructure

import (
	"context"
	"time"
)

type StatusPublisher interface {
	Execute(now time.Time)
}

func RunStatusClock(ctx context.Context, interval time.Duration, publisher StatusPublisher) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			publisher.Execute(now)
		}
	}
}
