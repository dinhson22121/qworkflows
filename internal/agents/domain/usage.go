package domain

const LongPromptTokens = 100_000

// CacheCreation1h is the part of CacheCreation written to the one-hour cache.
type TokenUsage struct {
	Input           int64
	Output          int64
	CacheRead       int64
	CacheCreation   int64
	CacheCreation1h int64
}

type UsageRate struct {
	Model      string
	Fast       bool
	LongPrompt bool
}

func (u TokenUsage) Total() int64 {
	return u.PromptTokens() + u.Output
}

func (u TokenUsage) PromptTokens() int64 {
	return u.Input + u.CacheRead + u.CacheCreation
}

func (u TokenUsage) Add(other TokenUsage) TokenUsage {
	return TokenUsage{
		Input:           u.Input + other.Input,
		Output:          u.Output + other.Output,
		CacheRead:       u.CacheRead + other.CacheRead,
		CacheCreation:   u.CacheCreation + other.CacheCreation,
		CacheCreation1h: u.CacheCreation1h + other.CacheCreation1h,
	}
}

func (u TokenUsage) Sub(other TokenUsage) TokenUsage {
	return TokenUsage{
		Input:           u.Input - other.Input,
		Output:          u.Output - other.Output,
		CacheRead:       u.CacheRead - other.CacheRead,
		CacheCreation:   u.CacheCreation - other.CacheCreation,
		CacheCreation1h: u.CacheCreation1h - other.CacheCreation1h,
	}
}
