package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/companion/application"
	"github.com/dinhson22121/qworkflows/internal/companion/domain"
)

type stubModel struct {
	resp application.ModelResponse
}

func (s stubModel) Complete(context.Context, application.ModelRequest) (application.ModelResponse, error) {
	return s.resp, nil
}

func TestHandlerTalkAndNotice(t *testing.T) {
	h := application.NewHarness(application.HarnessConfig{
		Model: stubModel{resp: application.ModelResponse{
			Text:  "All agents look steady.",
			Usage: domain.Usage{InputTokens: 20, OutputTokens: 10},
		}},
	})
	handler := NewHandler(application.NewTalk(h), application.NewNotice(h))

	talkReq := httptest.NewRequest(http.MethodPost, "/api/companion/talk", bytes.NewBufferString(`{"message":"status?","lang":"en"}`))
	talkRec := httptest.NewRecorder()
	handler.HandleTalk(talkRec, talkReq)
	if talkRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", talkRec.Code)
	}
	var rep ReplyDTO
	if err := json.Unmarshal(talkRec.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Text != "All agents look steady." || rep.Meter.InputTokens != 20 {
		t.Fatalf("unexpected reply dto: %+v", rep)
	}

	noticeReq := httptest.NewRequest(http.MethodPost, "/api/companion/notice", bytes.NewBufferString(`{"events":[{"kind":"finished","subject":"agy","detail":"done"}],"lang":"en"}`))
	noticeRec := httptest.NewRecorder()
	handler.HandleNotice(noticeRec, noticeReq)
	if noticeRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", noticeRec.Code)
	}
	var nResp NoticeResponse
	if err := json.Unmarshal(noticeRec.Body.Bytes(), &nResp); err != nil {
		t.Fatal(err)
	}
	if nResp.Suppressed || nResp.Reply == nil || nResp.EventCount != 1 {
		t.Fatalf("unexpected notice response: %+v", nResp)
	}
}

func TestHandlerRejectsBadMethodAndInvalidJSON(t *testing.T) {
	handler := NewHandler(nil, nil)

	rec := httptest.NewRecorder()
	handler.HandleTalk(rec, httptest.NewRequest(http.MethodGet, "/api/companion/talk", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}

	rec2 := httptest.NewRecorder()
	handler.HandleTalk(rec2, httptest.NewRequest(http.MethodPost, "/api/companion/talk", nil))
	if rec2.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", rec2.Code)
	}

	h := application.NewHarness(application.HarnessConfig{Model: stubModel{}})
	ready := NewHandler(application.NewTalk(h), application.NewNotice(h))
	rec3 := httptest.NewRecorder()
	ready.HandleNotice(rec3, httptest.NewRequest(http.MethodPost, "/api/companion/notice", bytes.NewBufferString(`{bad`)))
	if rec3.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec3.Code)
	}
}
