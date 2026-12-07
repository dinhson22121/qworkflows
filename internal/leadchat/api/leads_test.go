package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

const (
	otherLeadID = "lead2"
	otherDir    = "/home/other/secret-repo"
	catalogDir  = "/catalog/unlisted-project"
)

type listBody struct {
	Leads []struct {
		ID         string   `json:"id"`
		State      string   `json:"state"`
		PendingIDs []string `json:"pendingIds"`
	} `json:"leads"`
	Terminal []struct {
		ID string `json:"id"`
	} `json:"terminal"`
	Projects []struct {
		Name string `json:"name"`
	} `json:"projects"`
	Models []string `json:"models"`
}

func TestListLeadsNeverExposesProjectOrSessionDirs(t *testing.T) {
	other := baseSession()
	other.ID = otherLeadID
	other.Dir = otherDir
	env := newEnv(t, func(d *Deps) {
		d.List = fakeList{calls: &fakeCalls{}, sessions: []application.SessionInfo{baseSession(), other}}
		d.Projects = fakeProjects{
			projects: []domain.Project{{Name: "thiepmoi", Dir: catalogDir}},
			models:   []string{"opus"},
		}
	})
	rec := env.get(t, "/api/leads")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, leaked := range []string{otherDir, catalogDir, "/secret/projects", `"dir"`} {
		if strings.Contains(body, leaked) {
			t.Fatalf("list response leaked %q: %s", leaked, body)
		}
	}
}

func TestListLeadsShapeAndNonNilSlices(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		s := baseSession()
		s.PendingIDs = nil
		d.List = fakeList{calls: &fakeCalls{}, sessions: []application.SessionInfo{s}}
		d.Projects = fakeProjects{}
	})
	rec := env.get(t, "/api/leads")
	var body listBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Leads) != 1 || body.Leads[0].ID != testLeadID || body.Leads[0].State != "busy" {
		t.Fatalf("leads = %+v", body.Leads)
	}
	if body.Leads[0].PendingIDs == nil {
		t.Fatal("pendingIds must be an empty array, not null")
	}
	if body.Projects == nil || body.Terminal == nil {
		t.Fatal("projects and terminal must be arrays, not null")
	}
}

func TestListLeadsReturnsProjectNamesAndModelsOnly(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.get(t, "/api/leads")
	var body listBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Projects) != 1 || body.Projects[0].Name != "thiepmoi" {
		t.Fatalf("projects = %+v", body.Projects)
	}
	if len(body.Models) != 2 {
		t.Fatalf("models = %v", body.Models)
	}
}

func TestListLeadsIncludesTerminalSessionsWithoutParentLinks(t *testing.T) {
	env := newEnv(t, func(d *Deps) {
		d.Terminal = fakeTerminal{sessions: []TerminalSession{{
			ID: "agent-1", Project: "thiepmoi", Model: "opus", Team: "dev",
			Status: "running", Duration: 90 * time.Second, ParentID: testCLISessID, Tokens: 10, Type: "general-purpose",
		}}}
	})
	rec := env.get(t, "/api/leads")
	body := rec.Body.String()
	if !strings.Contains(body, `"durationSeconds":90`) || !strings.Contains(body, `"id":"agent-1"`) {
		t.Fatalf("terminal entry missing: %s", body)
	}
	if strings.Contains(body, testCLISessID) {
		t.Fatalf("parent CLI session id leaked: %s", body)
	}
}

func TestStartLeadResponseOmitsCLISessionID(t *testing.T) {
	env := newEnv(t, nil)
	rec := env.postJSON(t, "/api/leads", jsonStartBody)
	if strings.Contains(rec.Body.String(), testCLISessID) {
		t.Fatalf("cli session id leaked: %s", rec.Body.String())
	}
}

func TestAuditClampsLimit(t *testing.T) {
	cases := []struct {
		query string
		want  int
	}{
		{"", defaultAuditLimit},
		{"limit=abc", defaultAuditLimit},
		{"limit=0", defaultAuditLimit},
		{"limit=-5", defaultAuditLimit},
		{"limit=7", 7},
		{"limit=500", maxAuditLimit},
	}
	for _, c := range cases {
		calls := &fakeCalls{}
		env := newEnv(t, func(d *Deps) {
			d.Audit = fakeAudit{calls: calls}
		})
		rec := env.get(t, "/api/leads/audit?"+c.query)
		if rec.Code != http.StatusOK {
			t.Fatalf("%q: status %d", c.query, rec.Code)
		}
		if calls.limit != c.want {
			t.Fatalf("%q: limit %d want %d", c.query, calls.limit, c.want)
		}
	}
}

func TestAuditRedactsSummaryAndOmitsUser(t *testing.T) {
	entries := []domain.AuditEntry{{
		At:        testNow,
		User:      "private@example.com",
		SessionID: testLeadID,
		Project:   "thiepmoi",
		RequestID: "req-1",
		Tool:      "Bash",
		Summary:   "curl -H " + testSecret,
		Outcome:   domain.AuditAllow,
		By:        testUser,
	}}
	env := newEnv(t, func(d *Deps) {
		d.Audit = fakeAudit{calls: &fakeCalls{}, entries: entries}
		d.Redact = func(s string) string { return strings.ReplaceAll(s, testSecret, testRedacted) }
	})
	rec := env.get(t, "/api/leads/audit")
	body := rec.Body.String()
	if strings.Contains(body, testSecret) {
		t.Fatalf("secret leaked: %s", body)
	}
	if !strings.Contains(body, testRedacted) {
		t.Fatalf("redaction not applied: %s", body)
	}
	if strings.Contains(body, "private@example.com") {
		t.Fatalf("audit user leaked: %s", body)
	}
}

func TestAuditResponseCarriesPartialFlag(t *testing.T) {
	for _, partial := range []bool{true, false} {
		env := newEnv(t, func(d *Deps) {
			d.Audit = fakeAudit{calls: &fakeCalls{}, partial: partial}
		})
		rec := env.get(t, "/api/leads/audit")

		want := `"partial":false`
		if partial {
			want = `"partial":true`
		}
		if !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("partial=%v: body %s lacks %s", partial, rec.Body.String(), want)
		}
	}
}

func TestListLeadsCalledWithCallerUser(t *testing.T) {
	calls := &fakeCalls{}
	env := newEnv(t, func(d *Deps) {
		d.List = fakeList{calls: calls, sessions: []application.SessionInfo{baseSession()}}
		d.UserOf = func(*http.Request) string { return otherUser }
	})
	env.get(t, "/api/leads")
	if calls.user != otherUser {
		t.Fatalf("list user = %q want %q", calls.user, otherUser)
	}
}

func TestAuditCalledWithCallerUser(t *testing.T) {
	calls := &fakeCalls{}
	env := newEnv(t, func(d *Deps) {
		d.Audit = fakeAudit{calls: calls}
		d.UserOf = func(*http.Request) string { return otherUser }
	})
	env.get(t, "/api/leads/audit")
	if calls.user != otherUser {
		t.Fatalf("audit user = %q want %q", calls.user, otherUser)
	}
}
