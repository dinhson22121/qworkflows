package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

const MaxSteps = 6

type HarnessConfig struct {
	Model       Model
	Observatory Observatory
	Notes       NotesStore
	Redactor    Redactor
	Clock       Clock
	Budget      domain.Budget
	Fallback    FallbackFunc
}

type Harness struct {
	model       Model
	observatory Observatory
	notes       NotesStore
	redactor    Redactor
	clock       Clock
	budget      domain.Budget
	ledger      domain.DayLedger
	fallback    FallbackFunc
	mu          sync.Mutex
}

func NewHarness(cfg HarnessConfig) *Harness {
	clk := cfg.Clock
	if clk == nil {
		clk = SystemClock{}
	}
	red := cfg.Redactor
	if red == nil {
		red = DefaultRedactor{}
	}
	fb := cfg.Fallback
	if fb == nil {
		fb = DefaultFallback
	}
	return &Harness{
		model:       cfg.Model,
		observatory: cfg.Observatory,
		notes:       cfg.Notes,
		redactor:    red,
		clock:       clk,
		budget:      domain.NewBudget(cfg.Budget.DailyTokens),
		fallback:    fb,
	}
}

func (h *Harness) RemainingTokens() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ledger.Remaining(h.budget, h.clock.Now())
}

func (h *Harness) redact(text string) string {
	return h.redactor.Redact(text)
}

func (h *Harness) makeFallback(lang string, reason FallbackReason, meter domain.Meter) domain.Reply {
	rep := h.fallback(lang, reason)
	rep.Fallback = true
	rep.Meter = meter
	return rep
}

func (h *Harness) runLoop(ctx context.Context, lang string, initialMessages []domain.Turn) (domain.Reply, domain.Meter, FallbackReason) {
	var meter domain.Meter
	if h.model == nil {
		return h.makeFallback(lang, FallbackError, meter), meter, FallbackError
	}
	state := loopState{mood: domain.MoodIdle, gesture: domain.GestureIdle}
	messages := append([]domain.Turn(nil), initialMessages...)
	sysPrompt := BuildSystemPrompt(lang)
	tools := ToolDefs()

	for step := 0; step < MaxSteps; step++ {
		if h.isBudgetExhausted() {
			return h.makeFallback(lang, FallbackBudget, meter), meter, FallbackBudget
		}
		if ctx.Err() != nil {
			return h.makeFallback(lang, FallbackTimeout, meter), meter, FallbackTimeout
		}
		req := ModelRequest{
			SystemPrompt: sysPrompt,
			Messages:     messages,
			Tools:        tools,
			Meter:        h.formatMeter(meter),
		}
		resp, err := h.model.Complete(ctx, req)
		if err != nil {
			reason := classifyError(ctx, err)
			return h.makeFallback(lang, reason, meter), meter, reason
		}
		meter.Add(resp.Usage)
		h.consumeTokens(resp.Usage.TotalTokens())

		if len(resp.ToolCalls) == 0 {
			text := strings.TrimSpace(h.redact(resp.Text))
			if text == "" {
				return h.makeFallback(lang, FallbackError, meter), meter, FallbackError
			}
			rep := domain.NewReply(text, state.gesture, state.mood, state.draft)
			rep.Meter = meter
			return rep, meter, FallbackNone
		}
		messages = append(messages, h.executeCalls(ctx, resp.ToolCalls, &state)...)
	}
	return h.makeFallback(lang, FallbackMaxSteps, meter), meter, FallbackMaxSteps
}

func (h *Harness) executeCalls(ctx context.Context, calls []ToolCall, state *loopState) []domain.Turn {
	out := make([]domain.Turn, 0, len(calls))
	for _, call := range calls {
		result := h.executeTool(ctx, call, state)
		out = append(out, domain.Turn{
			Role:       domain.RoleTool,
			Content:    result,
			ToolCallID: call.ID,
			ToolName:   call.Name,
		})
	}
	return out
}

func (h *Harness) isBudgetExhausted() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ledger.Exhausted(h.budget, h.clock.Now())
}

func (h *Harness) consumeTokens(tokens int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ledger.Consume(tokens, h.clock.Now())
}

func (h *Harness) formatMeter(meter domain.Meter) string {
	h.mu.Lock()
	rem := h.ledger.Remaining(h.budget, h.clock.Now())
	h.mu.Unlock()
	return fmt.Sprintf("%s remaining=%d", meter.Summary(), rem)
}

func (h *Harness) loadNotesTurn(ctx context.Context) (domain.Turn, bool) {
	if h.notes == nil {
		return domain.Turn{}, false
	}
	n, err := h.notes.Load(ctx)
	if err != nil || strings.TrimSpace(n.Text) == "" {
		return domain.Turn{}, false
	}
	clean := domain.NewNotes(h.redact(n.Text), n.UpdatedAt)
	return domain.Turn{
		Role:    domain.RoleSystem,
		Content: "Private notes:\n" + clean.Text,
	}, true
}

func classifyError(ctx context.Context, err error) FallbackReason {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || ctx.Err() != nil {
		return FallbackTimeout
	}
	return FallbackError
}
