package domain

import (
	"encoding/json"
	"fmt"
)

type SubagentMeta struct {
	AgentType   string
	Description string
	Model       string
	Finished    bool
}

type rawMeta struct {
	AgentType         string `json:"agentType"`
	Description       string `json:"description"`
	Model             string `json:"model"`
	PickedEffortModel string `json:"pickedEffortModel"`
	Finished          bool   `json:"finished"`
}

func ParseMeta(data []byte) (SubagentMeta, error) {
	var raw rawMeta
	if err := json.Unmarshal(data, &raw); err != nil {
		return SubagentMeta{}, fmt.Errorf("parse subagent meta: %w", err)
	}
	return SubagentMeta{
		AgentType:   raw.AgentType,
		Description: raw.Description,
		Model:       effortOrModel(raw),
		Finished:    raw.Finished,
	}, nil
}

func effortOrModel(raw rawMeta) string {
	if raw.PickedEffortModel != "" {
		return raw.PickedEffortModel
	}
	return raw.Model
}
