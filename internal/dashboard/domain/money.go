package domain

const tokensPerMillion = 1_000_000

func CostUSD(tokens int64, pricePerMillion float64) float64 {
	return float64(tokens) * pricePerMillion / tokensPerMillion
}
