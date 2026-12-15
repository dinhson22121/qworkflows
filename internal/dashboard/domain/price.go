package domain

const (
	tokensPerMillion       = 1_000_000
	cacheWrite5mMultiplier = 1.25
	cacheWrite1hMultiplier = 2
	fastModeMultiplier     = 2
)

// Price holds USD rates per million tokens.
type Price struct {
	Input     float64
	Output    float64
	CacheRead float64
}

type ModelPrice struct {
	Standard   Price
	LongPrompt *Price
}

type BillableTokens struct {
	Input        int64
	Output       int64
	CacheRead    int64
	CacheWrite5m int64
	CacheWrite1h int64
}

func (p ModelPrice) CostUSD(tokens BillableTokens, longPrompt, fast bool) float64 {
	price := p.Standard
	if longPrompt && p.LongPrompt != nil {
		price = *p.LongPrompt
	}
	cost := price.costUSD(tokens)
	if fast {
		cost *= fastModeMultiplier
	}
	return cost
}

func (p Price) costUSD(tokens BillableTokens) float64 {
	input := float64(tokens.Input) +
		float64(tokens.CacheWrite5m)*cacheWrite5mMultiplier +
		float64(tokens.CacheWrite1h)*cacheWrite1hMultiplier
	total := input*p.Input + float64(tokens.Output)*p.Output + float64(tokens.CacheRead)*p.CacheRead
	return total / tokensPerMillion
}
