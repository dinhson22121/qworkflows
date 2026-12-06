package infrastructure

import (
	"context"
	"time"
)

const defaultPollInterval = 5 * time.Second

type Refresher interface {
	Execute(ctx context.Context)
}

type Poller struct {
	Refresher Refresher
	Interval  time.Duration
}

func (p Poller) Run(ctx context.Context) {
	p.Refresher.Execute(ctx)
	ticker := time.NewTicker(p.interval())
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.Refresher.Execute(ctx)
		}
	}
}

func (p Poller) interval() time.Duration {
	if p.Interval > 0 {
		return p.Interval
	}
	return defaultPollInterval
}
