package application

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

func askQuestionText(h *harness, requestID, text string) {
	h.proc.emit(ProcessEvent{
		Kind:      ProcPermissionRequest,
		RequestID: requestID,
		ToolName:  domain.QuestionTool,
		ToolUseID: "tu-" + requestID,
		Input: map[string]any{"questions": []any{map[string]any{
			"question": text,
			"options":  []any{map[string]any{"label": "Yes"}, map[string]any{"label": "No"}},
		}}},
	})
}

func TestQuestionEventCarriesNoRawInput(t *testing.T) {
	for name, padding := range map[string]int{"short": 0, "across the summary limit": 145} {
		t.Run(name, func(t *testing.T) {
			h := newHarnessWithRedactor(t, redactTestSecret)
			info, sub := h.startAndInit()
			text := strings.Repeat("x ", padding) + "use " + testSecret + " now?"

			askQuestionText(h, "r1", text)
			asked := nextKind(t, sub.Live, domain.EventPermission)
			replayed, err := SubscribeLead{Sessions: h.sessions}.Execute(testUser, info.ID, 0)
			if err != nil {
				t.Fatal(err)
			}
			if err := answerQuestion(h, info.ID, "r1", []domain.QuestionAnswer{pick(0)}); err != nil {
				t.Fatal(err)
			}

			if asked.Detail != "" {
				t.Errorf("detail = %q, want empty", asked.Detail)
			}
			shown := fmt.Sprintf("%+v %+v %+v", asked, replayed.Replay, h.audit.snapshot())
			if strings.Contains(shown, testSecret[:6]) {
				t.Errorf("secret leaked: %s", shown)
			}
		})
	}
}

func TestAllowOnAPendingQuestionIsRefusedAndKeepsItPending(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askQuestion(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	err := DecidePermission{Sessions: h.sessions}.Execute(testUser, info.ID, "r1", true)

	if !errors.Is(err, ErrInvalidDecision) {
		t.Fatalf("err = %v, want ErrInvalidDecision", err)
	}
	if n := len(h.proc.responded()); n != 0 {
		t.Fatalf("responses = %d, want 0", n)
	}
	if err := answerQuestion(h, info.ID, "r1", []domain.QuestionAnswer{pick(0)}); err != nil {
		t.Fatalf("question no longer pending: %v", err)
	}
}
