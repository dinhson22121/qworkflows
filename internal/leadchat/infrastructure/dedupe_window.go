package infrastructure

import "crypto/sha256"

const dedupeWindowSize = 4096

type dedupeKey = [sha256.Size]byte

type dedupeWindow struct {
	keys  map[dedupeKey]struct{}
	order []dedupeKey
	next  int
}

func newDedupeWindow() *dedupeWindow {
	return &dedupeWindow{
		keys:  make(map[dedupeKey]struct{}, dedupeWindowSize),
		order: make([]dedupeKey, 0, dedupeWindowSize),
	}
}

func (w *dedupeWindow) markSeen(key string) bool {
	if w == nil {
		return false
	}
	sum := dedupeKey(sha256.Sum256([]byte(key)))
	if _, dup := w.keys[sum]; dup {
		return true
	}
	w.remember(sum)
	return false
}

func (w *dedupeWindow) remember(sum dedupeKey) {
	if len(w.order) < dedupeWindowSize {
		w.order = append(w.order, sum)
	} else {
		delete(w.keys, w.order[w.next])
		w.order[w.next] = sum
		w.next = (w.next + 1) % dedupeWindowSize
	}
	w.keys[sum] = struct{}{}
}
