package infrastructure

import (
	"encoding/json"
	"time"
)

type listResponse struct {
	Items []runDTO `json:"items"`
}

type runDTO struct {
	ID               int64          `json:"id"`
	RepoName         string         `json:"repo_name"`
	Branch           string         `json:"branch"`
	TicketKey        string         `json:"ticket_key"`
	Commit           string         `json:"commit"`
	Trigger          string         `json:"trigger"`
	Status           string         `json:"status"`
	Error            string         `json:"error"`
	CreatedAt        time.Time      `json:"created_at"`
	Findings         findingsDTO    `json:"findings"`
	EstimatedCostUSD float64        `json:"estimated_cost_usd"`
	Provenance       *provenanceDTO `json:"provenance"`
}

type findingsDTO struct {
	Critical int `json:"critical"`
	Major    int `json:"major"`
	Minor    int `json:"minor"`
	Info     int `json:"info"`
}

type provenanceDTO struct {
	Model string `json:"model"`
}

type detailDTO struct {
	runDTO
	Report *reportDTO `json:"report"`
}

type reportDTO struct {
	Gate     *gateDTO          `json:"gate"`
	Findings []json.RawMessage `json:"findings"`
}

type gateDTO struct {
	Passed *bool `json:"passed"`
}
