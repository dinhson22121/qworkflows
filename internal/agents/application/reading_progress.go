package application

import "sync"

type ReadingProgress struct {
	publisher EventPublisher

	mu          sync.Mutex
	activeScans int
	totalBytes  int64
	doneBytes   int64
	lastActive  bool
	lastPercent int
}

func NewReadingProgress(publisher EventPublisher) *ReadingProgress {
	return &ReadingProgress{publisher: publisher, lastPercent: -1}
}

func (p *ReadingProgress) Begin(totalBytes int64) {
	p.mu.Lock()
	p.activeScans++
	if totalBytes > 0 {
		p.totalBytes += totalBytes
	}
	st, changed := p.transitionLocked()
	p.mu.Unlock()
	if changed {
		p.publish(st)
	}
}

func (p *ReadingProgress) Advance(bytes int64) {
	if bytes <= 0 {
		return
	}
	p.mu.Lock()
	p.doneBytes += bytes
	st, changed := p.transitionLocked()
	p.mu.Unlock()
	if changed {
		p.publish(st)
	}
}

func (p *ReadingProgress) Finish() {
	p.mu.Lock()
	if p.activeScans > 0 {
		p.activeScans--
	}
	if p.activeScans == 0 {
		p.totalBytes = 0
		p.doneBytes = 0
	}
	st, changed := p.transitionLocked()
	p.mu.Unlock()
	if changed {
		p.publish(st)
	}
}

func (p *ReadingProgress) Status() ReadingStatus {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.statusLocked()
}

func (p *ReadingProgress) statusLocked() ReadingStatus {
	if p.activeScans == 0 {
		return ReadingStatus{Active: false, Percent: 100}
	}
	if p.totalBytes <= 0 {
		return ReadingStatus{Active: true, Percent: 0}
	}
	pct := int((p.doneBytes * 100) / p.totalBytes)
	if pct < 0 {
		pct = 0
	}
	if pct > 99 {
		pct = 99
	}
	return ReadingStatus{Active: true, Percent: pct}
}

func (p *ReadingProgress) transitionLocked() (ReadingStatus, bool) {
	st := p.statusLocked()
	if st.Active == p.lastActive && st.Percent == p.lastPercent {
		return st, false
	}
	p.lastActive = st.Active
	p.lastPercent = st.Percent
	return st, true
}

func (p *ReadingProgress) publish(st ReadingStatus) {
	if p.publisher == nil {
		return
	}
	copyStatus := st
	p.publisher.Publish(Event{Kind: EventReadingProgress, Reading: &copyStatus})
}
