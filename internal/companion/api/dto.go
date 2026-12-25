package api

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/application"
	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

type TalkRequest struct {
	Message string `json:"message"`
}

type DraftDTO struct {
	LeadID string `json:"lead_id"`
	Text   string `json:"text"`
}

type MeterDTO struct {
	Steps         int     `json:"steps"`
	ContextTokens int64   `json:"context_tokens"`
	InputTokens   int64   `json:"input_tokens"`
	OutputTokens  int64   `json:"output_tokens"`
	CachedTokens  int64   `json:"cached_tokens"`
	CacheCreation int64   `json:"cache_creation_tokens"`
	CostUSD       float64 `json:"cost_usd"`
	ElapsedMs     int64   `json:"elapsed_ms"`
}

type ReplyDTO struct {
	Question string    `json:"question"`
	Text     string    `json:"text"`
	Gesture  string    `json:"gesture"`
	Mood     string    `json:"mood"`
	Draft    *DraftDTO `json:"draft,omitempty"`
	Fallback bool      `json:"fallback"`
	Meter    MeterDTO  `json:"meter"`
}

type LineDTO struct {
	Role    string    `json:"role"`
	Text    string    `json:"text"`
	Gesture string    `json:"gesture,omitempty"`
	Mood    string    `json:"mood,omitempty"`
	Draft   *DraftDTO `json:"draft,omitempty"`
	At      time.Time `json:"at"`
}

type StateDTO struct {
	On          bool      `json:"on"`
	TokensUsed  int64     `json:"tokens_used"`
	TokensLimit int64     `json:"tokens_limit"`
	Busy        bool      `json:"busy"`
	Lines       []LineDTO `json:"lines"`
}

func toStateDTO(status application.Status) StateDTO {
	lines := make([]LineDTO, 0, len(status.Lines))
	for _, line := range status.Lines {
		lines = append(lines, LineDTO{
			Role: string(line.Role), Text: line.Text, Gesture: string(line.Gesture),
			Mood: string(line.Mood), Draft: toDraftDTO(line.Draft), At: line.At,
		})
	}
	return StateDTO{On: true, TokensUsed: status.Used, TokensLimit: status.Limit, Busy: status.Busy, Lines: lines}
}

func toDraftDTO(draft *domain.Draft) *DraftDTO {
	if draft == nil {
		return nil
	}
	return &DraftDTO{LeadID: draft.LeadID, Text: draft.Text}
}

func toReplyDTO(r domain.Reply) ReplyDTO {
	dto := ReplyDTO{
		Text:     r.Text,
		Gesture:  string(r.Gesture),
		Mood:     string(r.Mood),
		Fallback: r.Fallback,
		Meter: MeterDTO{
			Steps:         r.Meter.Steps,
			ContextTokens: r.Meter.ContextTokens,
			InputTokens:   r.Meter.InputTokens,
			OutputTokens:  r.Meter.OutputTokens,
			CachedTokens:  r.Meter.CachedTokens,
			CacheCreation: r.Meter.CacheCreationTokens,
			CostUSD:       r.Meter.CostUSD,
			ElapsedMs:     r.Meter.Elapsed.Milliseconds(),
		},
	}
	dto.Draft = toDraftDTO(r.Draft)
	return dto
}
