package api

import (
	"time"

	"github.com/dinhson22121/qworkflows/internal/companion/application"
	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

type TalkRequest struct {
	Message string `json:"message"`
	Lang    string `json:"lang"`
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
	CostUSD       float64 `json:"cost_usd"`
	ElapsedMs     int64   `json:"elapsed_ms"`
}

type ReplyDTO struct {
	Text     string    `json:"text"`
	Gesture  string    `json:"gesture"`
	Mood     string    `json:"mood"`
	Draft    *DraftDTO `json:"draft,omitempty"`
	Fallback bool      `json:"fallback"`
	Meter    MeterDTO  `json:"meter"`
}

type EventDTO struct {
	Kind    string `json:"kind"`
	Subject string `json:"subject"`
	Detail  string `json:"detail"`
}

type NoticeRequest struct {
	Events []EventDTO `json:"events"`
	Lang   string     `json:"lang"`
}

type NoticeResponse struct {
	Suppressed bool      `json:"suppressed"`
	EventCount int       `json:"event_count"`
	Reply      *ReplyDTO `json:"reply,omitempty"`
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
			CostUSD:       r.Meter.CostUSD,
			ElapsedMs:     r.Meter.Elapsed.Milliseconds(),
		},
	}
	if r.Draft != nil {
		dto.Draft = &DraftDTO{
			LeadID: r.Draft.LeadID,
			Text:   r.Draft.Text,
		}
	}
	return dto
}

func toDomainEvents(in []EventDTO, now time.Time) []application.Event {
	out := make([]application.Event, 0, len(in))
	for _, e := range in {
		out = append(out, application.Event{
			Kind:    application.EventKind(e.Kind),
			Subject: e.Subject,
			Detail:  e.Detail,
			At:      now,
		})
	}
	return out
}
