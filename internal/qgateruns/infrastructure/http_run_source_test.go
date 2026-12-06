package infrastructure_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
	"github.com/dinhson22121/qworkflows/internal/qgateruns/infrastructure"
)

const (
	redactedAuth       = "[redacted]"
	testToken          = "synthetic-token-value"
	testCookie         = "session=synthetic-cookie-value"
	testRunsPath       = "/api/runs"
	testBadStatus      = http.StatusInternalServerError
	testOversizePad    = 2<<20 + 1
	testPadding        = " "
	testRunListBody    = `{"items":[{"id":61,"repo_name":"sample-repo","branch":"PROJ-17-x","ticket_key":"PROJ-17","commit":"1d0ff14","trigger":"push","status":"failed","error":null,"created_at":"2026-12-01T09:00:00Z","findings":{"critical":0,"major":1,"minor":0,"info":0},"estimated_cost_usd":0.32,"provenance":{"model":"sample-model"}}]}`
	testDetailBody     = `{"id":61,"repo_name":"sample-repo","branch":"PROJ-17-x","ticket_key":"PROJ-17","commit":"1d0ff14","trigger":"push","status":"failed","error":null,"created_at":"2026-12-01T09:00:00Z","findings":{"critical":0,"major":1,"minor":0,"info":0},"estimated_cost_usd":0.32,"provenance":{"model":"sample-model"},"report":{"gate":{"passed":false},"findings":[{"id":"a"},{"id":"b"}]}}`
	testNullReportBody = `{"id":7,"repo_name":"sample-repo","branch":"PROJ-7-x","ticket_key":"","commit":"","trigger":"manual","status":"running","error":null,"created_at":"2026-12-01T09:00:00Z","findings":{"critical":0,"major":0,"minor":0,"info":0},"estimated_cost_usd":null,"provenance":null,"report":null}`
)

func newServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func respondJSON(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}
}

func TestListRunsMapsResponseItemsToDomainRuns(t *testing.T) {
	server := newServer(t, respondJSON(testRunListBody))
	source := infrastructure.NewHTTPRunSource(server.URL, infrastructure.Auth{}, server.Client())

	runs, err := source.ListRuns(context.Background())

	if err != nil {
		t.Fatalf("ListRuns error = %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs = %d, want 1", len(runs))
	}
	run := runs[0]
	if run.ID != 61 || run.RepoName != "sample-repo" || run.Branch != "PROJ-17-x" {
		t.Errorf("identity fields = %+v", run)
	}
	if run.TicketKey != "PROJ-17" || run.Commit != "1d0ff14" || run.Trigger != "push" || run.Status != "failed" {
		t.Errorf("ticket/commit/trigger/status fields = %+v", run)
	}
	if run.Findings != (domain.SeverityCounts{Major: 1}) {
		t.Errorf("Findings = %+v, want major=1", run.Findings)
	}
	if run.CostUSD != 0.32 || run.Model != "sample-model" {
		t.Errorf("cost/model = %v/%q", run.CostUSD, run.Model)
	}
	if run.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero, want parsed timestamp")
	}
}

func TestListRunsSendsBearerTokenAndCookieWhenSet(t *testing.T) {
	var gotAuth, gotCookie, gotPath string
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotCookie = r.Header.Get("Cookie")
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`{"items":[]}`))
	})
	auth := infrastructure.Auth{Token: testToken, Cookie: testCookie}
	source := infrastructure.NewHTTPRunSource(server.URL+"/", auth, server.Client())

	if _, err := source.ListRuns(context.Background()); err != nil {
		t.Fatalf("ListRuns error = %v", err)
	}

	if gotAuth != "Bearer "+testToken {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if gotCookie != testCookie {
		t.Errorf("Cookie = %q", gotCookie)
	}
	if gotPath != testRunsPath {
		t.Errorf("path = %q, want %q (trailing slash trimmed)", gotPath, testRunsPath)
	}
}

func TestListRunsOmitsAuthHeadersWhenNotSet(t *testing.T) {
	var headers http.Header
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		headers = r.Header.Clone()
		_, _ = w.Write([]byte(`{"items":[]}`))
	})
	source := infrastructure.NewHTTPRunSource(server.URL, infrastructure.Auth{}, server.Client())

	if _, err := source.ListRuns(context.Background()); err != nil {
		t.Fatalf("ListRuns error = %v", err)
	}

	if _, ok := headers["Authorization"]; ok {
		t.Error("Authorization header sent without token")
	}
	if _, ok := headers["Cookie"]; ok {
		t.Error("Cookie header sent without cookie")
	}
}

func TestListRunsNonOKStatusErrorExcludesAuthAndBody(t *testing.T) {
	const secretBody = "server-side-secret-body"
	server := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(testBadStatus)
		_, _ = w.Write([]byte(secretBody))
	})
	auth := infrastructure.Auth{Token: testToken, Cookie: testCookie}
	source := infrastructure.NewHTTPRunSource(server.URL, auth, server.Client())

	_, err := source.ListRuns(context.Background())

	if err == nil {
		t.Fatal("ListRuns error = nil, want status error")
	}
	message := err.Error()
	for _, leaked := range []string{testToken, testCookie, secretBody} {
		if strings.Contains(message, leaked) {
			t.Errorf("error %q leaks %q", message, leaked)
		}
	}
	if !strings.Contains(message, strconv.Itoa(testBadStatus)) {
		t.Errorf("error %q does not mention status", message)
	}
}

func TestListRunsReturnsErrorForInvalidJSON(t *testing.T) {
	server := newServer(t, respondJSON(`{"items":`))
	source := infrastructure.NewHTTPRunSource(server.URL, infrastructure.Auth{}, server.Client())

	if _, err := source.ListRuns(context.Background()); err == nil {
		t.Fatal("ListRuns error = nil, want decode error")
	}
}

func TestListRunsReturnsErrorWhenBodyExceedsLimit(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"items":[`))
		_, _ = w.Write([]byte(strings.Repeat(testPadding, testOversizePad)))
		_, _ = w.Write([]byte(`]}`))
	})
	source := infrastructure.NewHTTPRunSource(server.URL, infrastructure.Auth{}, server.Client())

	if _, err := source.ListRuns(context.Background()); err == nil {
		t.Fatal("ListRuns error = nil, want error for oversized body")
	}
}

func TestListRunsReturnsErrorWhenServerUnreachable(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	url := server.URL
	server.Close()
	source := infrastructure.NewHTTPRunSource(url, infrastructure.Auth{}, nil)

	if _, err := source.ListRuns(context.Background()); err == nil {
		t.Fatal("ListRuns error = nil, want connection error")
	}
}

func TestListRunsReturnsErrorWhenBaseURLInvalid(t *testing.T) {
	source := infrastructure.NewHTTPRunSource("http://[::1", infrastructure.Auth{}, nil)

	if _, err := source.ListRuns(context.Background()); err == nil {
		t.Fatal("ListRuns error = nil, want request build error")
	}
}

func TestListRunsReturnsErrorWhenContextCanceled(t *testing.T) {
	server := newServer(t, respondJSON(testRunListBody))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	source := infrastructure.NewHTTPRunSource(server.URL, infrastructure.Auth{}, server.Client())

	if _, err := source.ListRuns(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("ListRuns error = %v, want context.Canceled", err)
	}
}

func TestGetDetailBuildsIDPathAndMapsGateAndFindings(t *testing.T) {
	var gotPath string
	server := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(testDetailBody))
	})
	source := infrastructure.NewHTTPRunSource(server.URL, infrastructure.Auth{Token: testToken}, server.Client())

	detail, err := source.GetDetail(context.Background(), 61)

	if err != nil {
		t.Fatalf("GetDetail error = %v", err)
	}
	if gotPath != testRunsPath+"/61" {
		t.Errorf("path = %q, want %q", gotPath, testRunsPath+"/61")
	}
	if detail.ID != 61 || detail.Status != "failed" || detail.Model != "sample-model" {
		t.Errorf("detail run = %+v", detail.Run)
	}
	if detail.GatePassed == nil || *detail.GatePassed {
		t.Errorf("GatePassed = %v, want false", detail.GatePassed)
	}
	if detail.FindingCount != 2 {
		t.Errorf("FindingCount = %d, want 2", detail.FindingCount)
	}
}

func TestGetDetailLeavesGateNilAndCountZeroWhenReportNull(t *testing.T) {
	server := newServer(t, respondJSON(testNullReportBody))
	source := infrastructure.NewHTTPRunSource(server.URL, infrastructure.Auth{}, server.Client())

	detail, err := source.GetDetail(context.Background(), 7)

	if err != nil {
		t.Fatalf("GetDetail error = %v", err)
	}
	if detail.GatePassed != nil {
		t.Errorf("GatePassed = %v, want nil", *detail.GatePassed)
	}
	if detail.FindingCount != 0 {
		t.Errorf("FindingCount = %d, want 0", detail.FindingCount)
	}
	if detail.Model != "" || detail.CostUSD != 0 || detail.TicketKey != "" {
		t.Errorf("nullable fields not zeroed: %+v", detail.Run)
	}
}

func TestGetDetailLeavesGateNilWhenGateObjectMissing(t *testing.T) {
	server := newServer(t, respondJSON(`{"id":9,"status":"passed","report":{"findings":[]}}`))
	source := infrastructure.NewHTTPRunSource(server.URL, infrastructure.Auth{}, server.Client())

	detail, err := source.GetDetail(context.Background(), 9)

	if err != nil {
		t.Fatalf("GetDetail error = %v", err)
	}
	if detail.GatePassed != nil {
		t.Errorf("GatePassed = %v, want nil", *detail.GatePassed)
	}
}

func TestGetDetailMapsGatePassedTrue(t *testing.T) {
	server := newServer(t, respondJSON(`{"id":3,"status":"passed","report":{"gate":{"passed":true},"findings":[]}}`))
	source := infrastructure.NewHTTPRunSource(server.URL, infrastructure.Auth{}, server.Client())

	detail, err := source.GetDetail(context.Background(), 3)

	if err != nil {
		t.Fatalf("GetDetail error = %v", err)
	}
	if detail.GatePassed == nil || !*detail.GatePassed {
		t.Errorf("GatePassed = %v, want true", detail.GatePassed)
	}
}

func TestGetDetailReturnsErrorForNonOKStatus(t *testing.T) {
	server := newServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	source := infrastructure.NewHTTPRunSource(server.URL, infrastructure.Auth{}, server.Client())

	if _, err := source.GetDetail(context.Background(), 404); err == nil {
		t.Fatal("GetDetail error = nil, want status error")
	}
}

func TestGetDetailReturnsErrorForInvalidJSON(t *testing.T) {
	server := newServer(t, respondJSON(`not-json`))
	source := infrastructure.NewHTTPRunSource(server.URL, infrastructure.Auth{}, server.Client())

	if _, err := source.GetDetail(context.Background(), 1); err == nil {
		t.Fatal("GetDetail error = nil, want decode error")
	}
}

func TestListRunsWorksWithDefaultClientWhenNil(t *testing.T) {
	server := newServer(t, respondJSON(`{"items":[]}`))
	source := infrastructure.NewHTTPRunSource(server.URL, infrastructure.Auth{}, nil)

	if _, err := source.ListRuns(context.Background()); err != nil {
		t.Fatalf("ListRuns with default client error = %v", err)
	}
}

func TestAuthAlwaysFormatsAsRedacted(t *testing.T) {
	auth := infrastructure.Auth{Token: testToken, Cookie: testCookie}
	formats := []string{
		auth.String(),
		auth.GoString(),
		fmt.Sprint(auth),
		fmt.Sprintf("%v", auth),
		fmt.Sprintf("%+v", auth),
		fmt.Sprintf("%#v", auth),
		fmt.Sprintf("%s", auth),
		fmt.Sprintf("%q", auth),
	}
	for _, formatted := range formats {
		if formatted != redactedAuth {
			t.Errorf("formatted auth = %q, want %q", formatted, redactedAuth)
		}
	}
}
