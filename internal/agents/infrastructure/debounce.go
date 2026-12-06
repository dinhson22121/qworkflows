package infrastructure

import (
	"context"
	"time"
)

type debouncer struct {
	ctx    context.Context
	delay  time.Duration
	ready  chan string
	timers map[string]*time.Timer
}

func newDebouncer(ctx context.Context, delay time.Duration) *debouncer {
	return &debouncer{
		ctx:    ctx,
		delay:  delay,
		ready:  make(chan string),
		timers: map[string]*time.Timer{},
	}
}

func (d *debouncer) schedule(path string) {
	d.cancel(path)
	d.timers[path] = time.AfterFunc(d.delay, func() {
		select {
		case d.ready <- path:
		case <-d.ctx.Done():
		}
	})
}

func (d *debouncer) fired(path string) {
	delete(d.timers, path)
}

func (d *debouncer) cancel(path string) {
	if timer, ok := d.timers[path]; ok {
		timer.Stop()
		delete(d.timers, path)
	}
}

func (d *debouncer) stopAll() {
	for path := range d.timers {
		d.cancel(path)
	}
}
