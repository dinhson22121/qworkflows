package application

import (
	"errors"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const questionDeployText = "Deploy to prod?"

func askQuestion(h *harness, requestID string) {
	askQuestionLabels(h, requestID, "Yes", "No")
}

func askQuestionLabels(h *harness, requestID string, labels ...string) {
	options := make([]any, 0, len(labels))
	for _, label := range labels {
		options = append(options, map[string]any{"label": label})
	}
	h.proc.emit(ProcessEvent{
		Kind:      ProcPermissionRequest,
		RequestID: requestID,
		ToolName:  domain.QuestionTool,
		ToolUseID: "tu-" + requestID,
		Input: map[string]any{"questions": []any{map[string]any{
			"question": questionDeployText,
			"options":  options,
		}}},
	})
}

func answerQuestion(h *harness, id, requestID string, answers []domain.QuestionAnswer) error {
	return AnswerQuestion{Sessions: h.sessions}.Execute(testUser, id, requestID, answers)
}

func pick(indexes ...int) domain.QuestionAnswer {
	return domain.QuestionAnswer{Selected: indexes}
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

	if err := answerQuestion(h, info.ID, "r1", []domain.QuestionAnswer{pick(0)}); err != nil {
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

	if err := answerQuestion(h, info.ID, "r1", []domain.QuestionAnswer{{Text: "  "}}); !errors.Is(err, ErrInvalidAnswers) {
		t.Fatalf("blank answer err = %v, want ErrInvalidAnswers", err)
	}
	if err := answerQuestion(h, info.ID, "r1", []domain.QuestionAnswer{pick(0), pick(1)}); !errors.Is(err, ErrInvalidAnswers) {
		t.Fatalf("extra answer err = %v, want ErrInvalidAnswers", err)
	}
	if got := h.infoOf(info.ID); len(got.PendingIDs) != 1 {
		t.Fatalf("pending after invalid answers = %v, want r1", got.PendingIDs)
	}
	if err := answerQuestion(h, info.ID, "r1", []domain.QuestionAnswer{pick(1)}); err != nil {
		t.Fatalf("valid answer after rejects: %v", err)
	}
}

func TestAnswerQuestionIsAcceptedOnce(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askQuestion(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)
	if err := answerQuestion(h, info.ID, "r1", []domain.QuestionAnswer{pick(0)}); err != nil {
		t.Fatalf("first answer: %v", err)
	}

	if err := answerQuestion(h, info.ID, "r1", []domain.QuestionAnswer{pick(1)}); !errors.Is(err, ErrUnknownRequest) {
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

	if err := answerQuestion(h, info.ID, "r1", []domain.QuestionAnswer{pick(0)}); !errors.Is(err, ErrUnknownRequest) {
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

func TestAnswerCarriesOriginalLabelWhileTheCardShowsRedacted(t *testing.T) {
	h := newHarnessWithRedactor(t, redactTestSecret)
	info, sub := h.startAndInit()
	askQuestionLabels(h, "r1", testSecret, "No")
	shown := nextKind(t, sub.Live, domain.EventPermission)
	if shown.Questions[0].Options[0].Label != testRedactedTok {
		t.Fatalf("card label = %q, want redacted", shown.Questions[0].Options[0].Label)
	}

	if err := answerQuestion(h, info.ID, "r1", []domain.QuestionAnswer{pick(0)}); err != nil {
		t.Fatalf("AnswerQuestion: %v", err)
	}

	if got := h.proc.responded(); len(got) != 1 || got[0].message != "The user answered: "+questionDeployText+": "+testSecret {
		t.Fatalf("answer sent to lead = %+v, want the original label", got)
	}
}

func TestAnswerRejectsOptionThatWasNotOffered(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askQuestion(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	if err := answerQuestion(h, info.ID, "r1", []domain.QuestionAnswer{pick(5)}); !errors.Is(err, ErrInvalidAnswers) {
		t.Fatalf("invented option err = %v, want ErrInvalidAnswers", err)
	}
}

func TestSkippingQuestionAuditsSkipped(t *testing.T) {
	h := newHarness(t)
	info, sub := h.startAndInit()
	askQuestion(h, "r1")
	nextKind(t, sub.Live, domain.EventPermission)

	if err := decide(h, info.ID, "r1", false); err != nil {
		t.Fatalf("skip: %v", err)
	}

	if entry := h.audit.snapshot()[0]; entry.Outcome != domain.AuditSkipped {
		t.Fatalf("audit = %+v, want skipped", entry)
	}
	if decided := nextKind(t, sub.Live, domain.EventPermissionDecided); decided.Decision != string(domain.AuditSkipped) {
		t.Fatalf("decided = %+v", decided)
	}
}

func TestQuestionTimeoutSaysTimeRanOut(t *testing.T) {
	h := newHarness(t)
	h.sessions.approvalTimeout = 20 * time.Millisecond
	_, sub := h.startAndInit()
	askQuestion(h, "r1")

	decided := nextKind(t, sub.Live, domain.EventPermissionDecided)

	if decided.Decision != string(DisplayQuestionTimeout) {
		t.Fatalf("decided = %+v, want question timeout display", decided)
	}
	if got := h.proc.responded(); len(got) != 1 || got[0] != (fakeResponse{"r1", false, reasonQuestionTimeout}) {
		t.Fatalf("responses = %+v", got)
	}
	if entry := h.audit.snapshot()[0]; entry.Outcome != domain.AuditTimeout {
		t.Fatalf("audit = %+v, want timeout", entry)
	}
}
