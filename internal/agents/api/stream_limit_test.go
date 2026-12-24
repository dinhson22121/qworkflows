package api

import "testing"

func TestStreamLimiterRefusesStreamsBeyondTheLimitPerUser(t *testing.T) {
	limiter := newStreamLimiter()
	for range maxStreamsPerUser {
		if !limiter.acquire("owner@example.com") {
			t.Fatal("acquire refused a stream within the limit")
		}
	}

	if limiter.acquire("owner@example.com") {
		t.Fatal("acquire allowed a stream beyond the limit")
	}
	if !limiter.acquire("other@example.com") {
		t.Fatal("the limit leaked into another user")
	}
	limiter.release("owner@example.com")
	if !limiter.acquire("owner@example.com") {
		t.Fatal("a released slot was not reusable")
	}
}
