package domain

import (
	"crypto/sha256"
	"time"
)

type PendingToolSnapshot struct {
	ID     string       `json:"id"`
	Kind   ActivityKind `json:"kind"`
	Detail string       `json:"detail,omitempty"`
	Since  time.Time    `json:"since"`
}

type MessageUsageSnapshot struct {
	Model string     `json:"model,omitempty"`
	Usage TokenUsage `json:"usage"`
	Fast  bool       `json:"fast,omitempty"`
	At    time.Time  `json:"at,omitempty"`
}

type AgentSnapshot struct {
	ID                string                          `json:"id"`
	Kind              Kind                            `json:"kind"`
	ParentID          string                          `json:"parent_id,omitempty"`
	Sandbox           string                          `json:"sandbox,omitempty"`
	Tool              string                          `json:"tool,omitempty"`
	ProjectDir        string                          `json:"project_dir,omitempty"`
	Project           string                          `json:"project,omitempty"`
	Cwd               string                          `json:"cwd,omitempty"`
	Branch            string                          `json:"branch,omitempty"`
	AgentType         string                          `json:"agent_type,omitempty"`
	Description       string                          `json:"description,omitempty"`
	Model             string                          `json:"model,omitempty"`
	Finished          bool                            `json:"finished,omitempty"`
	Epoch             int                             `json:"epoch,omitempty"`
	FirstSeen         time.Time                       `json:"first_seen,omitempty"`
	LastActivity      time.Time                       `json:"last_activity,omitempty"`
	LastFailureAt     time.Time                       `json:"last_failure_at,omitempty"`
	TranscriptPath    string                          `json:"transcript_path,omitempty"`
	HasUsage          bool                            `json:"has_usage,omitempty"`
	UsageByMessage    map[string]MessageUsageSnapshot `json:"usage_by_message,omitempty"`
	UnkeyedUsage      []MessageUsageSnapshot          `json:"unkeyed_usage,omitempty"`
	MetaModel         string                          `json:"meta_model,omitempty"`
	ModelObserved     bool                            `json:"model_observed,omitempty"`
	ProjectFromCwd    bool                            `json:"project_from_cwd,omitempty"`
	NextSeq           int64                           `json:"next_seq,omitempty"`
	Pending           []PendingToolSnapshot           `json:"pending,omitempty"`
	Turn              int                             `json:"turn,omitempty"`
	SessionTitle      string                          `json:"session_title,omitempty"`
	Renamed           bool                            `json:"renamed,omitempty"`
	Request           string                          `json:"request,omitempty"`
	RequestSaysEnough bool                            `json:"request_says_enough,omitempty"`
}

func (a *Agent) Snapshot() AgentSnapshot {
	snap := AgentSnapshot{
		ID:                a.ID,
		Kind:              a.Kind,
		ParentID:          a.ParentID,
		Sandbox:           a.Sandbox,
		Tool:              a.Tool,
		ProjectDir:        a.ProjectDir,
		Project:           a.Project,
		Cwd:               a.Cwd,
		Branch:            a.Branch,
		AgentType:         a.AgentType,
		Description:       a.Description,
		Model:             a.Model,
		Finished:          a.Finished,
		Epoch:             a.Epoch,
		FirstSeen:         a.FirstSeen,
		LastActivity:      a.LastActivity,
		LastFailureAt:     a.LastFailureAt,
		TranscriptPath:    a.TranscriptPath,
		HasUsage:          a.hasUsage,
		MetaModel:         a.metaModel,
		ModelObserved:     a.modelObserved,
		ProjectFromCwd:    a.projectFromCwd,
		NextSeq:           a.nextSeq,
		Turn:              int(a.turn),
		SessionTitle:      a.sessionTitle,
		Renamed:           a.renamed,
		Request:           a.request,
		RequestSaysEnough: a.requestSaysEnough,
	}
	if len(a.usageByMessage) > 0 {
		snap.UsageByMessage = make(map[string]MessageUsageSnapshot, len(a.usageByMessage))
		for id, rec := range a.usageByMessage {
			snap.UsageByMessage[id] = MessageUsageSnapshot{Model: rec.Model, Usage: rec.Usage, Fast: rec.Fast, At: rec.At}
		}
	}
	if len(a.unkeyedUsage) > 0 {
		snap.UnkeyedUsage = make([]MessageUsageSnapshot, len(a.unkeyedUsage))
		for i, rec := range a.unkeyedUsage {
			snap.UnkeyedUsage[i] = MessageUsageSnapshot{Model: rec.Model, Usage: rec.Usage, Fast: rec.Fast, At: rec.At}
		}
	}
	if len(a.pending) > 0 {
		snap.Pending = make([]PendingToolSnapshot, len(a.pending))
		for i, p := range a.pending {
			snap.Pending[i] = PendingToolSnapshot{ID: p.id, Kind: p.activity.Kind, Detail: p.activity.Detail, Since: p.activity.Since}
		}
	}
	return snap
}

func RestoreAgent(s AgentSnapshot) *Agent {
	a := &Agent{
		ID:                s.ID,
		Kind:              s.Kind,
		ParentID:          s.ParentID,
		Sandbox:           s.Sandbox,
		Tool:              s.Tool,
		ProjectDir:        s.ProjectDir,
		Project:           s.Project,
		Cwd:               s.Cwd,
		Branch:            s.Branch,
		AgentType:         s.AgentType,
		Description:       s.Description,
		Model:             s.Model,
		Finished:          s.Finished,
		Epoch:             s.Epoch,
		FirstSeen:         s.FirstSeen,
		LastActivity:      s.LastActivity,
		LastFailureAt:     s.LastFailureAt,
		TranscriptPath:    s.TranscriptPath,
		MessagesCompacted: s.TranscriptPath != "",
		Tokens:            map[string]TokenUsage{},
		usageByMessage:    map[string]messageUsage{},
		seenBlocks:        map[[sha256.Size]byte]struct{}{},
		hasUsage:          s.HasUsage,
		metaModel:         s.MetaModel,
		modelObserved:     s.ModelObserved,
		projectFromCwd:    s.ProjectFromCwd,
		nextSeq:           s.NextSeq,
		turn:              turnState(s.Turn),
		sessionTitle:      s.SessionTitle,
		renamed:           s.Renamed,
		request:           s.Request,
		requestSaysEnough: s.RequestSaysEnough,
	}
	for id, rec := range s.UsageByMessage {
		a.usageByMessage[id] = messageUsage{Model: rec.Model, Usage: rec.Usage, Fast: rec.Fast, At: rec.At}
		a.Tokens[rec.Model] = a.Tokens[rec.Model].Add(rec.Usage)
	}
	for _, rec := range s.UnkeyedUsage {
		a.unkeyedUsage = append(a.unkeyedUsage, messageUsage{Model: rec.Model, Usage: rec.Usage, Fast: rec.Fast, At: rec.At})
		a.Tokens[rec.Model] = a.Tokens[rec.Model].Add(rec.Usage)
	}
	for _, p := range s.Pending {
		a.pending = append(a.pending, pendingTool{id: p.ID, activity: Activity{Kind: p.Kind, Detail: p.Detail, Since: p.Since}})
	}
	return a
}

func (a *Agent) ApplySnapshot(s AgentSnapshot) {
	restored := RestoreAgent(s)
	hadMeta := a.TranscriptPath == "" && (a.AgentType != "" || a.Description != "" || a.Finished || a.metaModel != "")
	if hadMeta {
		preserveFreshMeta(restored, a)
	}
	*a = *restored
}

func preserveFreshMeta(dst, fresh *Agent) {
	if fresh.AgentType != "" {
		dst.AgentType = fresh.AgentType
	}
	if fresh.Description != "" {
		dst.Description = fresh.Description
	}
	if fresh.Finished {
		dst.Finished = true
	}
	if fresh.metaModel != "" {
		dst.metaModel = fresh.metaModel
		if !dst.modelObserved {
			dst.Model = fresh.metaModel
		}
	}
}
