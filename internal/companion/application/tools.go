package application

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

const (
	ToolLook  = "look"
	ToolAct   = "act"
	ToolNote  = "note"
	ToolDraft = "draft"
)

func ToolDefs() []ToolDef {
	return []ToolDef{
		{
			Name:        ToolLook,
			Description: "Read-only lookup of agents, history, or cost.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"topic": map[string]any{"type": "string", "enum": []string{"agents", "history", "cost"}},
					"query": map[string]any{"type": "string"},
				},
				"required": []string{"topic"},
			},
		},
		{
			Name:        ToolAct,
			Description: "Set companion mood and gesture.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"mood":    map[string]any{"type": "string"},
					"gesture": map[string]any{"type": "string"},
				},
			},
		},
		{
			Name:        ToolNote,
			Description: "Rewrite private companion notes (max 4000 characters).",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"content": map[string]any{"type": "string"},
				},
				"required": []string{"content"},
			},
		},
		{
			Name:        ToolDraft,
			Description: "Prepare a draft message for the owner to review and send.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"target": map[string]any{"type": "string"},
					"text":   map[string]any{"type": "string"},
				},
				"required": []string{"target", "text"},
			},
		},
	}
}

type loopState struct {
	mood    domain.Mood
	gesture domain.Gesture
	draft   *domain.Draft
}

type lookArgs struct {
	Topic string `json:"topic"`
	Query string `json:"query"`
}

type actArgs struct {
	Mood    string `json:"mood"`
	Gesture string `json:"gesture"`
}

type noteArgs struct {
	Content string `json:"content"`
}

type draftArgs struct {
	Target string `json:"target"`
	Text   string `json:"text"`
}

func (h *Harness) executeTool(ctx context.Context, call ToolCall, state *loopState) string {
	switch call.Name {
	case ToolLook:
		return h.runLook(ctx, call.Arguments)
	case ToolAct:
		return h.runAct(call.Arguments, state)
	case ToolNote:
		return h.runNote(ctx, call.Arguments)
	case ToolDraft:
		return h.runDraft(call.Arguments, state)
	default:
		return fmt.Sprintf("error: unknown tool %q", call.Name)
	}
}

func (h *Harness) runLook(ctx context.Context, raw json.RawMessage) string {
	var args lookArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return "error: invalid arguments for look"
	}
	if h.observatory == nil {
		return "error: observatory unavailable"
	}
	topic := strings.ToLower(strings.TrimSpace(args.Topic))
	var (
		data string
		err  error
	)
	switch topic {
	case "agents":
		data, err = h.observatory.Agents(ctx)
	case "history":
		data, err = h.observatory.History(ctx, h.redact(args.Query))
	case "cost":
		data, err = h.observatory.Cost(ctx)
	default:
		return fmt.Sprintf("error: unsupported look topic %q", topic)
	}
	if err != nil {
		return fmt.Sprintf("error: look %s failed", topic)
	}
	return WrapUntrustedData("look:"+topic, h.redact(data), MaxLookRunes)
}

func (h *Harness) runAct(raw json.RawMessage, state *loopState) string {
	var args actArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return "error: invalid arguments for act"
	}
	if strings.TrimSpace(args.Mood) != "" {
		m, ok := domain.ParseMood(args.Mood)
		if !ok {
			return fmt.Sprintf("error: invalid mood %q", args.Mood)
		}
		state.mood = m
	}
	if strings.TrimSpace(args.Gesture) != "" {
		g, ok := domain.ParseGesture(args.Gesture)
		if !ok {
			return fmt.Sprintf("error: invalid gesture %q", args.Gesture)
		}
		state.gesture = g
	}
	return fmt.Sprintf("ok: mood=%s gesture=%s", state.mood, state.gesture)
}

func (h *Harness) runNote(ctx context.Context, raw json.RawMessage) string {
	var args noteArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return "error: invalid arguments for note"
	}
	if h.notes == nil {
		return "error: notes store unavailable"
	}
	notes := domain.NewNotes(h.redact(args.Content), h.clock.Now())
	if err := h.notes.Save(ctx, notes); err != nil {
		return "error: failed to save notes"
	}
	return fmt.Sprintf("ok: saved %d chars", len([]rune(notes.Text)))
}

func (h *Harness) runDraft(raw json.RawMessage, state *loopState) string {
	var args draftArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return "error: invalid arguments for draft"
	}
	target := strings.TrimSpace(h.redact(args.Target))
	text := strings.TrimSpace(h.redact(args.Text))
	if target == "" || text == "" {
		return "error: draft requires target and text"
	}
	state.draft = &domain.Draft{
		LeadID: domain.TruncateRunes(target, 120),
		Text:   domain.TruncateRunes(text, domain.MaxDraftRunes),
	}
	return "ok: draft prepared for owner review"
}
