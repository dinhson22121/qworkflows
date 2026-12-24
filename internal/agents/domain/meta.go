package domain

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path"
)

type SubagentMeta struct {
	AgentType   string
	Description string
	Model       string
	Finished    bool
	Workspace   string
}

type rawMeta struct {
	AgentType         string `json:"agentType"`
	Description       string `json:"description"`
	Model             string `json:"model"`
	PickedEffortModel string `json:"pickedEffortModel"`
	Finished          bool   `json:"finished"`

	Agy           *rawAgyDescriptor `json:"subagentDescriptor"`
	WorkspaceURIs []string          `json:"workspaceUris"`
}

type rawAgyDescriptor struct {
	TypeName string `json:"typeName"`
	Role     string `json:"role"`
}

func ParseMeta(data []byte) (SubagentMeta, error) {
	var raw rawMeta
	if err := json.Unmarshal(data, &raw); err != nil {
		return SubagentMeta{}, fmt.Errorf("parse subagent meta: %w", err)
	}
	if raw.Agy != nil {
		return SubagentMeta{AgentType: raw.Agy.TypeName, Description: raw.Agy.Role, Workspace: firstLocalFolder(raw.WorkspaceURIs)}, nil
	}
	return SubagentMeta{
		AgentType:   raw.AgentType,
		Description: raw.Description,
		Model:       launchModel(raw),
		Finished:    raw.Finished,
	}, nil
}

func launchModel(raw rawMeta) string {
	if raw.Model != "" {
		return raw.Model
	}
	return raw.PickedEffortModel
}

func firstLocalFolder(uris []string) string {
	for _, uri := range uris {
		if parsed, err := url.Parse(uri); err == nil && parsed.Scheme == "file" && path.IsAbs(parsed.Path) {
			return parsed.Path
		}
	}
	return ""
}
