package application

import (
	"context"
	"encoding/json"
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
	Phrases     Phrases
	Ledger      LedgerStore
	Audit       AuditSink
}

type Harness struct {
	model       Model
	observatory Observatory
	notes       NotesStore
	redactor    Redactor
	clock       Clock
	budget      domain.Budget
	phrases     Phrases
	store       LedgerStore
	audit       AuditSink
	transcript  transcript
	turn        chan struct{}
	mu          sync.Mutex
	ledger      domain.DayLedger
}

func NewHarness(cfg HarnessConfig) (*Harness, error) {
	if cfg.Redactor == nil || cfg.Phrases == nil {
		return nil, errors.New("companion needs a redactor and fallback phrases")
	}
	clk := cfg.Clock
	if clk == nil {
		clk = SystemClock{}
	}
	h := &Harness{
		model:       cfg.Model,
		observatory: cfg.Observatory,
		notes:       cfg.Notes,
		redactor:    cfg.Redactor,
		clock:       clk,
		budget:      domain.NewBudget(cfg.Budget.DailyTokens),
		phrases:     cfg.Phrases,
		store:       cfg.Ledger,
		audit:       cfg.Audit,
		turn:        make(chan struct{}, 1),
	}
	if cfg.Ledger != nil {
		state, err := cfg.Ledger.Load(context.Background())
		if err != nil {
			return nil, fmt.Errorf("read companion token ledger: %w", err)
		}
		h.ledger = domain.RestoreLedger(state)
	}
	return h, nil
}

func (h *Harness) acquire() bool {
	select {
	case h.turn <- struct{}{}:
		return true
	default:
		return false
	}
}

func (h *Harness) release() {
	<-h.turn
}

func (h *Harness) Wait() {
	h.turn <- struct{}{}
	h.release()
}

func (h *Harness) Used() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ledger.Used(h.clock.Now())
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
	rep := fallbackReply(h.phrases(lang, reason), reason)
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
		resp, err := h.model.Complete(ctx, ModelRequest{
			SystemPrompt: sysPrompt,
			Messages:     messages,
			Tools:        tools,
			Meter:        h.formatMeter(meter),
		})
		if err == nil || resp.Usage.TotalTokens() > 0 {
			meter.Add(resp.Usage)
			if saveErr := h.consumeTokens(ctx, resp.Usage.TotalTokens()); saveErr != nil {
				err = saveErr
			}
		}
		if err != nil {
			reason := classifyError(ctx, err)
			return h.makeFallback(lang, reason, meter), meter, reason
		}
		if len(resp.ToolCalls) == 0 {
			return h.answer(lang, resp.Text, state, meter)
		}
		messages = append(messages, h.executeCalls(ctx, resp.ToolCalls, &state)...)
	}
	return h.makeFallback(lang, FallbackMaxSteps, meter), meter, FallbackMaxSteps
}

func (h *Harness) answer(lang, raw string, state loopState, meter domain.Meter) (domain.Reply, domain.Meter, FallbackReason) {
	text := strings.TrimSpace(h.redact(raw))
	if text == "" {
		return h.makeFallback(lang, FallbackError, meter), meter, FallbackError
	}
	rep := domain.NewReply(text, state.gesture, state.mood, state.draft)
	rep.Meter = meter
	return rep, meter, FallbackNone
}

func (h *Harness) executeCalls(ctx context.Context, calls []ToolCall, state *loopState) []domain.Turn {
	out := make([]domain.Turn, 0, 2*len(calls))
	for _, call := range calls {
		result := h.executeTool(ctx, call, state)
		out = append(out, domain.Turn{Role: domain.RoleAssistant, Content: defuseMarkers(h.redact(writtenCall(call)))}, domain.Turn{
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

func (h *Harness) consumeTokens(ctx context.Context, tokens int64) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ledger.Consume(tokens, h.clock.Now())
	if h.store == nil {
		return nil
	}
	return h.store.Save(context.WithoutCancel(ctx), h.ledger.State())
}

func writtenCall(call ToolCall) string {
	raw, err := json.Marshal(struct {
		Tool      string          `json:"tool"`
		Arguments json.RawMessage `json:"arguments"`
	}{call.Name, call.Arguments})
	if err != nil {
		return call.Name
	}
	return string(raw)
}

func (h *Harness) formatMeter(meter domain.Meter) string {
	h.mu.Lock()
	rem := h.ledger.Remaining(h.budget, h.clock.Now())
	h.mu.Unlock()
	return fmt.Sprintf("%s tokens_left_today=%d", meter.Summary(), rem)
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
		Content: WrapUntrustedData("notes", clean.Text, domain.MaxNotesRunes),
	}, true
}

func classifyError(ctx context.Context, err error) FallbackReason {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || ctx.Err() != nil {
		return FallbackTimeout
	}
	return FallbackError
}
