package application

import (
	"context"
	"errors"
	"time"

	"github.com/dinhson22121/qworkflows/internal/panes/domain"
)

const (
	pauseAfterInput = 250 * time.Millisecond
	pauseAfterPaste = 120 * time.Millisecond
)

type action struct {
	input Input
	check func(Capture) error
	send  func(context.Context, domain.Target) error
}

func (p Ports) deliver(ctx context.Context, sessionID string, act action) (PaneView, error) {
	lock := p.Locks.For(sessionID)
	lock.Lock()
	defer lock.Unlock()
	ctx = context.WithoutCancel(ctx)

	first, raw, err := p.find(ctx, sessionID)
	if err != nil {
		return PaneView{}, err
	}
	if err := act.check(raw); err != nil {
		return PaneView{}, err
	}
	act.input.Pane = first.Name
	if err := p.Journal.Record(act.input); err != nil {
		return PaneView{}, err
	}
	again, err := p.recheckAndSend(ctx, sessionID, first, act)
	if err != nil {
		act.input.Outcome = OutcomeFailed
		return PaneView{}, errors.Join(err, p.Journal.Record(act.input))
	}
	p.Pause(pauseAfterInput)
	after, err := p.Screen.Capture(ctx, again)
	if err != nil {
		return PaneView{}, err
	}
	return viewOf(again, after, p.Redact, p.Writable), nil
}

func (p Ports) recheckAndSend(ctx context.Context, sessionID string, first domain.Target, act action) (domain.Target, error) {
	again, raw, err := p.find(ctx, sessionID)
	if err != nil {
		return domain.Target{}, err
	}
	if again != first {
		return domain.Target{}, ErrNotFound
	}
	if err := act.check(raw); err != nil {
		return domain.Target{}, err
	}
	return again, act.send(ctx, again)
}

func (p Ports) find(ctx context.Context, sessionID string) (domain.Target, Capture, error) {
	found, err := p.Locator.Find(ctx, sessionID)
	if err != nil {
		return domain.Target{}, Capture{}, err
	}
	raw, err := p.Screen.Capture(ctx, found)
	if err != nil {
		return domain.Target{}, Capture{}, err
	}
	return found, raw, nil
}
