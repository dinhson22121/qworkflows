package domain

type TokenUsage struct {
	Input         int64
	Output        int64
	CacheRead     int64
	CacheCreation int64
}

func (u TokenUsage) Total() int64 {
	return u.Input + u.Output + u.CacheRead + u.CacheCreation
}

func (u TokenUsage) Add(other TokenUsage) TokenUsage {
	return TokenUsage{
		Input:         u.Input + other.Input,
		Output:        u.Output + other.Output,
		CacheRead:     u.CacheRead + other.CacheRead,
		CacheCreation: u.CacheCreation + other.CacheCreation,
	}
}

func (u TokenUsage) Sub(other TokenUsage) TokenUsage {
	return TokenUsage{
		Input:         u.Input - other.Input,
		Output:        u.Output - other.Output,
		CacheRead:     u.CacheRead - other.CacheRead,
		CacheCreation: u.CacheCreation - other.CacheCreation,
	}
}
