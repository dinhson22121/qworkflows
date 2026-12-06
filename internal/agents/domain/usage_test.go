package domain

import "testing"

func TestTokenUsageTotalSumsAllCounters(t *testing.T) {
	tests := []struct {
		name  string
		usage TokenUsage
		want  int64
	}{
		{name: "zero usage", usage: TokenUsage{}, want: 0},
		{name: "input only", usage: TokenUsage{Input: 7}, want: 7},
		{name: "all counters", usage: TokenUsage{Input: 1, Output: 2, CacheRead: 3, CacheCreation: 4}, want: 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.usage.Total(); got != tt.want {
				t.Fatalf("Total() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestTokenUsageAddAndSubAreFieldWise(t *testing.T) {
	left := TokenUsage{Input: 10, Output: 20, CacheRead: 30, CacheCreation: 40}
	right := TokenUsage{Input: 1, Output: 2, CacheRead: 3, CacheCreation: 4}
	tests := []struct {
		name string
		got  TokenUsage
		want TokenUsage
	}{
		{name: "add sums each counter", got: left.Add(right), want: TokenUsage{Input: 11, Output: 22, CacheRead: 33, CacheCreation: 44}},
		{name: "sub subtracts each counter", got: left.Sub(right), want: TokenUsage{Input: 9, Output: 18, CacheRead: 27, CacheCreation: 36}},
		{name: "sub to zero", got: right.Sub(right), want: TokenUsage{}},
		{name: "add zero is identity", got: left.Add(TokenUsage{}), want: left},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Fatalf("got %+v, want %+v", tt.got, tt.want)
			}
		})
	}
}
