package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
	"github.com/dinhson22121/qworkflows/internal/platform/i18n"
)

const (
	jsonTextBody   = `{"text":"hello"}`
	jsonAllowBody  = `{"decision":"allow"}`
	jsonStartBody  = `{"project":"thiepmoi","model":"opus"}`
	pathMessages   = "/api/leads/" + testLeadID + "/messages"
	pathPermission = "/api/leads/" + testLeadID + "/permissions/req-1"
	pathStop       = "/api/leads/" + testLeadID + "/stop"
)

func TestHygieneRejectsWrongContentType(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.do(t, http.MethodPost, pathMessages, "text/plain", jsonTextBody)
	assertStatus(t, rec, http.StatusUnsupportedMediaType, codeUnsupportedMedia)
}

func TestHygieneRejectsMissingContentType(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.do(t, http.MethodPost, pathMessages, "", jsonTextBody)
	assertStatus(t, rec, http.StatusUnsupportedMediaType, codeUnsupportedMedia)
}

func TestHygieneAcceptsJSONWithCharset(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.do(t, http.MethodPost, pathMessages, "application/json; charset=utf-8", jsonTextBody)
	assertStatus(t, rec, http.StatusNoContent, "")
}

func TestHygieneRejectsOversizedBody(t *testing.T) {
	env := newEnv(t, nil)
	big := `{"text":"` + strings.Repeat("a", maxBodyBytes) + `"}`
	rec := env.postJSON(t, pathMessages, big)
	assertStatus(t, rec, http.StatusRequestEntityTooLarge, codeBodyTooLarge)
}

func TestHygieneAcceptsMaxLengthEscapedMessage(t *testing.T) {
	env := newEnv(t, nil)
	escapedRune := `\ud83d\ude00`
	body := `{"text":"` + strings.Repeat(escapedRune, application.MaxMessageRunes) + `"}`
	rec := env.postJSON(t, pathMessages, body)
	assertStatus(t, rec, http.StatusNoContent, "")
}

func TestHygieneAcceptsMaxLengthVietnameseMessage(t *testing.T) {
	env := newEnv(t, nil)
	body := `{"text":"` + strings.Repeat("ệ", 6000) + `"}`
	rec := env.postJSON(t, pathMessages, body)
	assertStatus(t, rec, http.StatusNoContent, "")
}

func TestHygieneRejectsUnknownField(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.postJSON(t, pathMessages, `{"text":"hi","extra":1}`)
	assertStatus(t, rec, http.StatusBadRequest, codeInvalidJSON)
}

func TestHygieneRejectsDuplicateKey(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.postJSON(t, pathMessages, `{"text":"a","text":"b"}`)
	assertStatus(t, rec, http.StatusBadRequest, codeInvalidJSON)
}

func TestHygieneRejectsTrailingValue(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.postJSON(t, pathMessages, `{"text":"a"}{"text":"b"}`)
	assertStatus(t, rec, http.StatusBadRequest, codeInvalidJSON)
}

func TestHygieneRejectsMalformedJSON(t *testing.T) {
	cases := []string{``, `[]`, `"str"`, `{"text":`, `{"text":"a"} junk`}
	for _, body := range cases {
		env := newEnv(t, nil)
		rec := env.postJSON(t, pathMessages, body)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("body %q: status %d want 400", body, rec.Code)
		}
	}
}

func TestHygieneRejectsInvalidLeadID(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.postJSON(t, "/api/leads/bad-id!/messages", jsonTextBody)
	assertStatus(t, rec, http.StatusBadRequest, codeInvalidID)
}

func TestHygieneRejectsInvalidRequestID(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.postJSON(t, "/api/leads/"+testLeadID+"/permissions/bad.id", jsonAllowBody)
	assertStatus(t, rec, http.StatusBadRequest, codeInvalidID)
}

func TestHygieneAcceptsRequestIDWithUnderscore(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.postJSON(t, "/api/leads/"+testLeadID+"/permissions/req_123", jsonAllowBody)
	assertStatus(t, rec, http.StatusNoContent, "")
	if env.calls.requestID != "req_123" {
		t.Fatalf("forwarded %+v", env.calls)
	}
}

func TestHygieneRejectsEmptyUser(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.UserOf = func(*http.Request) string { return "   " }
	})
	rec := env.postJSON(t, pathMessages, jsonTextBody)
	assertStatus(t, rec, http.StatusUnauthorized, codeUnauthorized)
}

func TestHygieneFailsClosedWithoutUserOf(t *testing.T) {
	env := newEnv(t, func(d *Deps) { d.UserOf = nil })
	rec := env.get(t, "/api/leads")
	assertStatus(t, rec, http.StatusUnauthorized, codeUnauthorized)
}

func TestSendMessageForwardsUserAndText(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.postJSON(t, pathMessages, jsonTextBody)
	assertStatus(t, rec, http.StatusNoContent, "")
	if env.calls.user != testUser || env.calls.id != testLeadID || env.calls.text != "hello" {
		t.Fatalf("forwarded %+v", env.calls)
	}
}

func TestSendMessageMapsUseCaseErrors(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{application.ErrNotFound, http.StatusNotFound, codeNotFound},
		{application.ErrEmptyText, http.StatusBadRequest, codeEmptyText},
		{application.ErrTextTooLong, http.StatusRequestEntityTooLarge, codeTextTooLong},
		{application.ErrSessionStopped, http.StatusConflict, codeSessionStopped},
		{errors.New("disk path /secret/x"), http.StatusInternalServerError, codeInternal},
	}
	for _, c := range cases {
		env := newEnv(t, func(d *Deps) {
			d.Send = fakeSend{calls: &fakeCalls{}, err: c.err}
		})
		rec := env.postJSON(t, pathMessages, jsonTextBody)
		assertStatus(t, rec, c.status, c.code)
		if body := rec.Body.String(); strings.Contains(body, "/secret") {
			t.Fatalf("response leaked internal error: %s", body)
		}
	}
}

func TestDecideMapsAllowAndDeny(t *testing.T) {
	env := newEnv(t, nil)
	assertStatus(t, env.postJSON(t, pathPermission, jsonAllowBody), http.StatusNoContent, "")
	if !env.calls.allow || env.calls.requestID != "req-1" {
		t.Fatalf("allow not forwarded: %+v", env.calls)
	}
	assertStatus(t, env.postJSON(t, pathPermission, `{"decision":"deny"}`), http.StatusNoContent, "")
	if env.calls.allow {
		t.Fatal("deny forwarded as allow")
	}
}

func TestDecideRejectsUnknownDecision(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.postJSON(t, pathPermission, `{"decision":"maybe"}`)
	assertStatus(t, rec, http.StatusBadRequest, codeInvalidDecision)
}

func TestDecideMapsUnknownRequestToConflict(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.Decide = fakeDecide{calls: &fakeCalls{}, err: application.ErrUnknownRequest}
	})
	rec := env.postJSON(t, pathPermission, jsonAllowBody)
	assertStatus(t, rec, http.StatusConflict, codeUnknownRequest)
}

func TestDecideMapsAllowOnAQuestionToBadRequest(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.Decide = fakeDecide{calls: &fakeCalls{}, err: application.ErrInvalidDecision}
	})
	rec := env.postJSON(t, pathPermission, jsonAllowBody)
	assertStatus(t, rec, http.StatusBadRequest, codeInvalidDecision)
}

func TestDecideAnswerForwardsAnswers(t *testing.T) {
	answers := []domain.QuestionAnswer{}
	env := newEnv(t, func(d *Deps) {
		d.Answer = fakeAnswer{calls: &fakeCalls{}, answers: &answers}
	})

	assertStatus(t, env.postJSON(t, pathPermission, `{"decision":"answer","answers":[{"selected":[1,2],"text":"staging"}]}`), http.StatusNoContent, "")

	if len(answers) != 1 || len(answers[0].Selected) != 2 || answers[0].Selected[1] != 2 || answers[0].Text != "staging" {
		t.Fatalf("answers forwarded = %+v", answers)
	}
}

func TestDecideAnswerMapsInvalidAnswersToBadRequest(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.Answer = fakeAnswer{calls: &fakeCalls{}, answers: &[]domain.QuestionAnswer{}, err: application.ErrInvalidAnswers}
	})

	rec := env.postJSON(t, pathPermission, `{"decision":"answer","answers":[]}`)

	assertStatus(t, rec, http.StatusBadRequest, codeInvalidAnswers)
}

func TestStopForwardsUser(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.do(t, http.MethodPost, pathStop, "", "")
	assertStatus(t, rec, http.StatusNoContent, "")
	if env.calls.user != testUser || env.calls.id != testLeadID {
		t.Fatalf("stop not forwarded: %+v", env.calls)
	}
}

func TestStartLeadReturnsCreatedSessionWithDir(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.postJSON(t, "/api/leads", jsonStartBody)
	assertStatus(t, rec, http.StatusCreated, "")
	if env.calls.user != testUser || env.calls.project != "thiepmoi" || env.calls.model != "opus" {
		t.Fatalf("start not forwarded: %+v", env.calls)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"dir":"/secret/projects/thiepmoi-wt"`) {
		t.Fatalf("created session should carry its own dir: %s", body)
	}
}

func TestStartLeadMapsProjectAndModelErrors(t *testing.T) {
	cases := []struct {
		err  error
		code string
	}{
		{application.ErrInvalidProject, codeInvalidProject},
		{application.ErrInvalidModel, codeInvalidModel},
		{application.ErrTooManySessions, codeTooManySessions},
	}
	for _, c := range cases {
		env := newEnv(t, func(d *Deps) {
			d.Start = fakeStart{calls: &fakeCalls{}, err: c.err}
		})
		rec := env.postJSON(t, "/api/leads", jsonStartBody)
		if rec.Code == http.StatusCreated {
			t.Fatalf("%v: unexpected 201", c.err)
		}
		assertStatus(t, rec, rec.Code, c.code)
	}
}

func TestNotFoundOnUnknownLead(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.Stop = fakeStop{calls: &fakeCalls{}, err: application.ErrNotFound}
	})
	rec := env.do(t, http.MethodPost, pathStop, "", "")
	assertStatus(t, rec, http.StatusNotFound, codeNotFound)
}

func TestResponsesAreNoStore(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.get(t, "/api/leads")
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
}

func TestMapUseCaseErrorFallsBackToInternal(t *testing.T) {
	status, code := mapUseCaseError(errors.New("anything"))
	if status != http.StatusInternalServerError || code != codeInternal {
		t.Fatalf("got %d %s", status, code)
	}
}

func TestUseCaseErrorsMapBusyAndUnsupportedPlatform(t *testing.T) {
	busyStatus, busyCode := mapUseCaseError(application.ErrLeadBusy)
	unsupportedStatus, unsupportedCode := mapUseCaseError(application.ErrUnsupportedPlatform)

	if busyStatus != http.StatusConflict || busyCode != codeLeadBusy {
		t.Errorf("busy = %d %s", busyStatus, busyCode)
	}
	if unsupportedStatus != http.StatusNotImplemented || unsupportedCode != codeUnsupportedPlatform {
		t.Errorf("unsupported = %d %s", unsupportedStatus, unsupportedCode)
	}
}

func TestEveryErrorCodeHasTranslationInBothLocales(t *testing.T) {
	bundle, err := i18n.Load()
	if err != nil {
		t.Fatalf("load i18n: %v", err)
	}
	for _, lang := range []i18n.Lang{i18n.VI, i18n.EN} {
		keys := bundle.Keys(lang)
		for _, code := range errorCodes {
			key := prefixError + code
			if !slices.Contains(keys, key) {
				t.Errorf("%s missing %s", lang, key)
			}
		}
	}
}

func assertStatus(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status %d want %d body=%s", rec.Code, status, rec.Body.String())
	}
	if code != "" && !strings.Contains(rec.Body.String(), `"error":"`+code+`"`) {
		t.Fatalf("body %s does not carry code %q", rec.Body.String(), code)
	}
}

func TestUseCaseErrorsMapNotReadyAndDeliveryFailed(t *testing.T) {
	notReadyStatus, notReadyCode := mapUseCaseError(application.ErrLeadNotReady)
	failedStatus, failedCode := mapUseCaseError(application.ErrDeliveryFailed)

	if notReadyStatus != http.StatusConflict || notReadyCode != codeLeadNotReady {
		t.Errorf("not ready = %d %s", notReadyStatus, notReadyCode)
	}
	if failedStatus != http.StatusBadGateway || failedCode != codeDeliveryFailed {
		t.Errorf("delivery failed = %d %s", failedStatus, failedCode)
	}
}
