package infrastructure

import (
	"context"
	"time"
)

type firing struct {
	path string
	id   uint64
}

type scheduled struct {
	id    uint64
	timer *time.Timer
}

type debouncer struct {
	ctx    context.Context
	delay  time.Duration
	ready  chan firing
	timers map[string]scheduled
	nextID uint64
}

func newDebouncer(ctx context.Context, delay time.Duration) *debouncer {
	return &debouncer{
		ctx:    ctx,
		delay:  delay,
		ready:  make(chan firing),
		timers: map[string]scheduled{},
	}
}

func (d *debouncer) schedule(path string) {
	d.cancel(path)
	d.nextID++
	current := firing{path: path, id: d.nextID}
	timer := time.AfterFunc(d.delay, func() { d.emit(current) })
	d.timers[path] = scheduled{id: current.id, timer: timer}
}

func (d *debouncer) emit(f firing) {
	select {
	case d.ready <- f:
	case <-d.ctx.Done():
	}
}

func (d *debouncer) fired(f firing) bool {
	current, ok := d.timers[f.path]
	if !ok || current.id != f.id {
		return false
	}
	delete(d.timers, f.path)
	return true
}

func (d *debouncer) cancel(path string) {
	if current, ok := d.timers[path]; ok {
		current.timer.Stop()
		delete(d.timers, path)
	}
}

func (d *debouncer) stopAll() {
	for path := range d.timers {
		d.cancel(path)
	}
}
