package application

import (
	"errors"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const questionDeployText = "Deploy to prod?"

func askQuestion(h *harness, requestID string) {
	h.proc.emit(ProcessEvent{
		Kind:      ProcPermissionRequest,
		RequestID: requestID,
		ToolName:  domain.QuestionTool,
		ToolUseID: "tu-" + requestID,
		Input: map[string]any{"questions": []any{map[string]any{
			"question": questionDeployText,
			"options": []any{
				map[string]any{"label": "Yes"},
				map[string]any{"label": "No"},
			},
		}}},
	})
}

func answerQuestion(h *harness, id, requestID string, answers []string) error {
	return AnswerQuestion{Sessions: h.sessions}.Execute(testUser, id, requestID, answers)
}

func TestQuestionWaitsForAnswerAndEmitsItsQuestions(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()

	askQuestion(h, "r1")

	ev := nextKind(t, sub.Live, domain.EventPermission)
	if len(ev.Questions) != 1 || ev.Questions[0].Text != questionDeployText || len(ev.Questions[0].Options) != 2 {
		t.Fatalf("permission event questions = %+v", ev.Questions)
	}
	if got := h.infoOf(info.ID).State; got != domain.StateWaitingApproval {
		t.Fatalf("state = %s, want waiting_approval", got)
	}
	if n := len(h.proc.responded()); n != 0 {
		t.Fatalf("responses before answer = %d, want 0", n)
	}
}

func TestAnswerQuestionDeniesWithTheAnswerAsMessage(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askQuestion(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	if err := answerQuestion(h, info.ID, "r1", []string{"Yes"}); err != nil {
		t.Fatalf("AnswerQuestion: %v", err)
	}

	want := fakeResponse{"r1", false, "The user answered: " + questionDeployText + ": Yes"}
	if got := h.proc.responded(); len(got) != 1 || got[0] != want {
		t.Fatalf("responses = %+v, want %+v", got, want)
	}
	if entry := h.audit.snapshot()[0]; entry.Outcome != domain.AuditAnswered || entry.By != byUser || entry.User != testUser {
		t.Fatalf("audit = %+v", entry)
	}
	if decided := nextKind(t, sub.Live, domain.EventPermissionDecided); decided.Decision != string(domain.AuditAnswered) {
		t.Fatalf("decided = %+v", decided)
	}
}

func TestAnswerQuestionRejectsInvalidAnswersAndKeepsItPending(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askQuestion(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	if err := answerQuestion(h, info.ID, "r1", []string{"  "}); !errors.Is(err, ErrInvalidAnswers) {
		t.Fatalf("blank answer err = %v, want ErrInvalidAnswers", err)
	}
	if err := answerQuestion(h, info.ID, "r1", []string{"Yes", "No"}); !errors.Is(err, ErrInvalidAnswers) {
		t.Fatalf("extra answer err = %v, want ErrInvalidAnswers", err)
	}
	if got := h.infoOf(info.ID); len(got.PendingIDs) != 1 {
		t.Fatalf("pending after invalid answers = %v, want r1", got.PendingIDs)
	}
	if err := answerQuestion(h, info.ID, "r1", []string{"No"}); err != nil {
		t.Fatalf("valid answer after rejects: %v", err)
	}
}

func TestAnswerQuestionIsAcceptedOnce(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askQuestion(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)
	if err := answerQuestion(h, info.ID, "r1", []string{"Yes"}); err != nil {
		t.Fatalf("first answer: %v", err)
	}

	if err := answerQuestion(h, info.ID, "r1", []string{"No"}); !errors.Is(err, ErrUnknownRequest) {
		t.Fatalf("second answer err = %v, want ErrUnknownRequest", err)
	}
	if n := len(h.proc.responded()); n != 1 {
		t.Fatalf("responses = %d, want 1", n)
	}
}

func TestSkippingQuestionDeniesWithNotAnsweredMessage(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askQuestion(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	if err := decide(h, info.ID, "r1", false); err != nil {
		t.Fatalf("skip: %v", err)
	}

	if got := h.proc.responded(); len(got) != 1 || got[0] != (fakeResponse{"r1", false, reasonQuestionSkipped}) {
		t.Fatalf("responses = %+v", got)
	}
}

func TestAnswerQuestionRejectsApprovalRequests(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askBash(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	if err := answerQuestion(h, info.ID, "r1", []string{"yes"}); !errors.Is(err, ErrUnknownRequest) {
		t.Fatalf("answer to approval err = %v, want ErrUnknownRequest", err)
	}
	if got := h.infoOf(info.ID); len(got.PendingIDs) != 1 {
		t.Fatalf("approval was settled by an answer: pending = %v", got.PendingIDs)
	}
}

func TestMalformedQuestionFallsBackToApprovalCard(t *testing.T) {
	h := newHarness(t)
	_, sub := h.startAndInit()
	h.proc.emit(ProcessEvent{
		Kind:      ProcPermissionRequest,
		RequestID: "r1",
		ToolName:  domain.QuestionTool,
		ToolUseID: "tu-r1",
		Input:     map[string]any{"questions": "Deploy?"},
	})

	ev := nextKind(t, sub.Live, domain.EventPermission)
	if len(ev.Questions) != 0 || ev.Detail == "" {
		t.Fatalf("malformed question event = %+v, want approval card with detail", ev)
	}
}
