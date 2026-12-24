package application

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
	"testing"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

func TestBuildHistoryGroupsByTicketAndComputesMetrics(t *testing.T) {
	lead := runningAgent("lead-1", "lead")
	lead.Kind = agentsapp.KindLead
	lead.Project = "qworkflows"
	lead.Branch = "feat/QES-147-history"
	lead.Description = "implement history groups"
	lead.FirstSeen = testNow.Add(-2 * time.Hour)
	lead.LastActivity = testNow.Add(-10 * time.Minute)
	lead.Duration = 30 * time.Minute
	lead.Status = agentsapp.StatusFinished
	lead.Model = "claude-opus-5-6"
	lead.ModelFamily = "opus"
	lead.Usage = map[agentsapp.UsageRate]agentsapp.TokenUsage{
		{Model: "claude-opus-5-6"}: {Input: 100_000, Output: 20_000},
	}
	lead.Tokens = agentsapp.TokenUsage{Input: 100_000, Output: 20_000}

	sub := runningAgent("sub-1", "general-purpose")
	sub.Kind = agentsapp.KindSubagent
	sub.ParentID = "lead-1"
	sub.Project = "qworkflows"
	sub.Branch = "feat/QES-147-history"
	sub.Description = "write tests"
	sub.FirstSeen = testNow.Add(-40 * time.Minute)
	sub.LastActivity = testNow.Add(-1 * time.Minute)
	sub.Duration = 20 * time.Minute
	sub.Status = agentsapp.StatusRunning
	sub.Model = "gemini-4-neon"
	sub.ModelFamily = "gemini"
	sub.Usage = map[agentsapp.UsageRate]agentsapp.TokenUsage{
		{Model: "gemini-4-neon"}: {Input: 1000, Output: 500},
	}
	sub.Tokens = agentsapp.TokenUsage{Input: 1000, Output: 500}

	solo := finishedAgent(runningAgent("solo-1", "code-reviewer"), testNow.Add(-3*time.Hour))
	solo.Project = "qgate"
	solo.Branch = ""
	solo.Duration = 12 * time.Minute

	uc := BuildHistory{Agents: fakeAgents{agents: []agentsapp.Summary{sub, lead, solo}}, Prices: domain.APIListPrices()}
	page := uc.Execute(HistoryFilter{}, testNow)

	if page.TotalSessions != 3 || page.TotalGroups != 2 {
		t.Fatalf("counts = %d sessions, %d groups; want 3, 2", page.TotalSessions, page.TotalGroups)
	}
	g := page.Groups[0]
	if g.AgentCount != 2 || g.Ticket != "QES-147" {
		t.Fatalf("group = %+v", g)
	}
	if g.Status != agentsapp.StatusRunning {
		t.Fatalf("group status = %q, want running when any member runs", g.Status)
	}
	wantSpan := (2 * time.Hour) - time.Minute
	if g.Duration != wantSpan {
		t.Fatalf("group span = %v, want %v", g.Duration, wantSpan)
	}
	if !g.Unpriced || g.Cost <= 0 {
		t.Fatalf("expected unpriced=true with positive priced part, got unpriced=%v cost=%v", g.Unpriced, g.Cost)
	}
	if !g.Agents[0].IsLead || g.Agents[0].ID != "lead-1" {
		t.Fatalf("expected lead first in group, got %+v", g.Agents)
	}
	if page.Groups[1].ID != "solo-1" || page.Groups[1].Duration != 12*time.Minute {
		t.Fatalf("solo group = %+v", page.Groups[1])
	}
}

func TestBuildHistoryLimitAndShowMore(t *testing.T) {
	agents := make([]agentsapp.Summary, 0, 60)
	for i := range 60 {
		a := runningAgent(fmt.Sprintf("ag-%02d", i), "dev")
		a.Branch = ""
		a.LastActivity = testNow.Add(-time.Duration(i) * time.Minute)
		agents = append(agents, a)
	}
	uc := BuildHistory{Agents: fakeAgents{agents: agents}, Prices: domain.APIListPrices()}

	first := uc.Execute(HistoryFilter{}, testNow)
	if first.ShownGroups != HistoryDefaultLimit || !first.HasMore || first.NextLimit != 100 {
		t.Fatalf("first = (shown %d, hasMore %v, next %d)", first.ShownGroups, first.HasMore, first.NextLimit)
	}
	if first.Groups[0].ID != "ag-00" || first.Groups[49].ID != "ag-49" {
		t.Fatalf("unexpected ordering: first=%s last=%s", first.Groups[0].ID, first.Groups[49].ID)
	}

	more := uc.Execute(HistoryFilter{Limit: 100}, testNow)
	if more.ShownGroups != 60 || more.HasMore {
		t.Fatalf("more = (shown %d, hasMore %v)", more.ShownGroups, more.HasMore)
	}
}

func TestBuildHistoryFiltersAutoOpenAndMarkMatchingAgents(t *testing.T) {
	lead := runningAgent("lead-a", "lead")
	lead.Kind = agentsapp.KindLead
	lead.Project = "qgate"
	lead.Branch = "feat/QES-200-auth"
	lead.Model = "claude-opus-5-6"
	lead.Description = "auth lead"
	lead.Status = agentsapp.StatusFinished

	sub := runningAgent("sub-a", "security-reviewer")
	sub.Kind = agentsapp.KindSubagent
	sub.ParentID = "lead-a"
	sub.Project = "qgate"
	sub.Branch = "feat/QES-200-auth"
	sub.Model = "claude-haiku-5-5"
	sub.Tool = "agy"
	sub.Description = "scan with sk-ant-api03-secretvalue1234567890"
	sub.Status = agentsapp.StatusRunning

	other := finishedAgent(runningAgent("other-1", "dev"), testNow.Add(-time.Hour))
	other.Project = "other"
	other.Branch = ""

	uc := BuildHistory{Agents: fakeAgents{agents: []agentsapp.Summary{lead, sub, other}}, Prices: domain.APIListPrices()}

	byModel := uc.Execute(HistoryFilter{Model: "claude-haiku-5-5", Source: "agy"}, testNow)
	if len(byModel.Groups) != 1 || !byModel.Groups[0].AutoOpen {
		t.Fatalf("expected 1 auto-opened group, got %+v", byModel.Groups)
	}
	if byModel.Groups[0].Agents[0].Matched || !byModel.Groups[0].Agents[1].Matched {
		t.Fatalf("expected only matching subagent marked, got %+v", byModel.Groups[0].Agents)
	}
	if strings.Contains(byModel.Groups[0].Agents[1].Task, "sk-ant-api03-secretvalue") {
		t.Fatalf("secret leaked in history task: %q", byModel.Groups[0].Agents[1].Task)
	}

	byTicket := uc.Execute(HistoryFilter{Query: "qes-200"}, testNow)
	if len(byTicket.Groups) != 1 {
		t.Fatalf("expected ticket search match, got %d groups", len(byTicket.Groups))
	}

	invalid := uc.Execute(HistoryFilter{Status: "bogus", Type: "nope", Model: "nope", Source: "nope", Project: "missing", Limit: -3}, testNow)
	if invalid.Filter.Status != "" || invalid.Filter.Type != "" || invalid.Filter.Model != "" || invalid.Filter.Source != "" || invalid.Filter.Project != "" || invalid.Filter.Limit != HistoryDefaultLimit {
		t.Fatalf("invalid filter not defaulted: %+v", invalid.Filter)
	}
	longQuery := strings.Repeat("a", MaxHistoryQueryRunes+20)
	capped := uc.Execute(HistoryFilter{Query: longQuery}, testNow)
	if len([]rune(capped.Filter.Query)) != MaxHistoryQueryRunes {
		t.Fatalf("query length = %d, want %d", len([]rune(capped.Filter.Query)), MaxHistoryQueryRunes)
	}
}

func TestBuildHistorySelectionForGroupChildAndNone(t *testing.T) {
	lead := runningAgent("lead-s", "lead")
	lead.Kind = agentsapp.KindLead
	lead.Branch = "feat/QES-300"
	sub := runningAgent("sub-s", "dev")
	sub.Kind = agentsapp.KindSubagent
	sub.ParentID = "lead-s"
	sub.Branch = "feat/QES-300"

	uc := BuildHistory{Agents: fakeAgents{agents: []agentsapp.Summary{lead, sub}}, Prices: domain.APIListPrices()}

	auto := uc.Execute(HistoryFilter{}, testNow)
	if auto.Selected == nil || auto.Selected.Explicit || !auto.Selected.IsGroup {
		t.Fatalf("expected auto-selected group, got %+v", auto.Selected)
	}

	closed := uc.Execute(HistoryFilter{Selected: HistorySelectedNone}, testNow)
	if closed.Selected != nil {
		t.Fatalf("expected nil selection when selected=none, got %+v", closed.Selected)
	}

	child := uc.Execute(HistoryFilter{Selected: "sub-s"}, testNow)
	if child.Selected == nil || !child.Selected.Explicit || child.Selected.IsGroup || child.Selected.Agent.ID != "sub-s" {
		t.Fatalf("expected explicit child selection, got %+v", child.Selected)
	}
	if !child.Groups[0].AutoOpen {
		t.Fatalf("expected parent group auto-opened when child is selected")
	}
}

func TestSanitizeCSVCellFormulaInjectionGuard(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"normal text", "normal text"},
		{"=CMD|' /C calc'!A0", "'=CMD|' /C calc'!A0"},
		{"+1+1", "'+1+1"},
		{"-2+3", "'-2+3"},
		{"@SUM(A1:A2)", "'@SUM(A1:A2)"},
		{"\t=1+1", "'\t=1+1"},
		{"\r=1+1", "'\r=1+1"},
	}
	for _, tc := range cases {
		if got := SanitizeCSVCell(tc.in); got != tc.want {
			t.Errorf("SanitizeCSVCell(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestBuildHistoryExportCSVSanitizesAndAppliesFilters(t *testing.T) {
	a := runningAgent("ag-csv-1", "dev")
	a.Project = "qworkflows"
	a.Branch = "feat/QES-147"
	a.Description = "=HYPERLINK(\"http://evil\",\"click\")"
	b := finishedAgent(runningAgent("ag-csv-2", "qa"), testNow.Add(-time.Hour))
	b.Project = "other"
	b.Description = "normal"

	uc := BuildHistory{Agents: fakeAgents{agents: []agentsapp.Summary{a, b}}, Prices: domain.APIListPrices()}
	var buf bytes.Buffer
	if err := uc.ExportCSV(&buf, HistoryFilter{Project: "qworkflows"}, testNow); err != nil {
		t.Fatalf("ExportCSV error: %v", err)
	}
	raw := buf.String()
	if !strings.HasPrefix(raw, utf8BOM) {
		t.Fatalf("expected UTF-8 BOM at start of CSV")
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(raw, utf8BOM))).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected header + 1 row, got %d rows: %v", len(rows), rows)
	}
	if rows[1][0] != "ag-csv-1" || rows[1][4] != "QES-147" {
		t.Fatalf("id/ticket = %q/%q, want ag-csv-1/QES-147", rows[1][0], rows[1][4])
	}
	if !strings.HasPrefix(rows[1][2], "'=HYPERLINK") {
		t.Fatalf("expected formula cell prefixed with apostrophe, got %q", rows[1][2])
	}
}

func TestBuildHistoryGroupsSubagentTicketsAcrossProjectsAndToolsAndConservesTotals(t *testing.T) {
	lead := runningAgent("lead-root", "lead")
	lead.Kind = agentsapp.KindLead
	lead.Project = "linhtinh"
	lead.Branch = ""
	lead.Description = "QES-999 lead description should not make a ticket"
	lead.Model = "claude-opus-5-6"
	lead.Usage = map[agentsapp.UsageRate]agentsapp.TokenUsage{
		{Model: "claude-opus-5-6"}: {Input: 10000, Output: 5000},
	}
	lead.Tokens = agentsapp.TokenUsage{Input: 10000, Output: 5000}

	subNoTicket := runningAgent("sub-sha", "general-purpose")
	subNoTicket.Kind = agentsapp.KindSubagent
	subNoTicket.ParentID = "lead-root"
	subNoTicket.Project = "linhtinh"
	subNoTicket.Branch = ""
	subNoTicket.Description = "use SHA-256 for session tokens"
	subNoTicket.Model = "claude-haiku-5-5"
	subNoTicket.Usage = map[agentsapp.UsageRate]agentsapp.TokenUsage{
		{Model: "claude-haiku-5-5"}: {Input: 2000, Output: 1000},
	}
	subNoTicket.Tokens = agentsapp.TokenUsage{Input: 2000, Output: 1000}

	subClaude := runningAgent("sub-143-claude", "general-purpose")
	subClaude.Kind = agentsapp.KindSubagent
	subClaude.ParentID = "lead-root"
	subClaude.Project = "qworkflows-wt"
	subClaude.Branch = ""
	subClaude.Tool = SourceClaudeCode
	subClaude.Description = "QES-143 new Workspace content"
	subClaude.LastActivity = testNow.Add(-1 * time.Minute)
	subClaude.Model = "claude-haiku-5-5"
	subClaude.Usage = map[agentsapp.UsageRate]agentsapp.TokenUsage{
		{Model: "claude-haiku-5-5"}: {Input: 50000, Output: 10000},
	}
	subClaude.Tokens = agentsapp.TokenUsage{Input: 50000, Output: 10000}

	subAgy := runningAgent("sub-143-agy", "general-purpose")
	subAgy.Kind = agentsapp.KindSubagent
	subAgy.ParentID = "lead-root"
	subAgy.Project = "linhtinh"
	subAgy.Branch = ""
	subAgy.Tool = "agy"
	subAgy.Description = "[QES-143] QA visual check"
	subAgy.LastActivity = testNow.Add(-2 * time.Minute)
	subAgy.Model = "gemini-4-neon"
	subAgy.Tokens = agentsapp.TokenUsage{Input: 8000, Output: 2000}

	all := []agentsapp.Summary{lead, subNoTicket, subClaude, subAgy}
	prices := domain.APIListPrices()
	uc := BuildHistory{Agents: fakeAgents{agents: all}, Prices: prices}
	page := uc.Execute(HistoryFilter{}, testNow)

	if page.TotalGroups != 2 {
		t.Fatalf("TotalGroups = %d, want 2 (QES-143 + lead-root session)", page.TotalGroups)
	}
	var ticketGroup, leadGroup HistoryGroup
	for _, g := range page.Groups {
		if g.Ticket == "QES-143" {
			ticketGroup = g
		} else {
			leadGroup = g
		}
	}
	if ticketGroup.AgentCount != 2 || ticketGroup.Task != "QES-143 new Workspace content" {
		t.Fatalf("ticketGroup = %+v", ticketGroup)
	}
	if ticketGroup.Project != "linhtinh, qworkflows-wt" {
		t.Fatalf("ticketGroup.Project = %q, want %q", ticketGroup.Project, "linhtinh, qworkflows-wt")
	}
	if leadGroup.AgentCount != 2 || leadGroup.Ticket != "" {
		t.Fatalf("leadGroup should contain lead + non-ticket subagent, got %+v", leadGroup)
	}

	var groupAgents int
	var groupTokens int64
	var groupCost float64
	for _, g := range page.Groups {
		groupAgents += g.AgentCount
		groupTokens += g.Tokens.Total
		groupCost += g.Cost
	}
	var wantTokens int64
	var wantCost float64
	for _, a := range all {
		wantTokens += a.Tokens.Total()
		wantCost += agentCost(a, prices)
	}
	if groupAgents != len(all) || groupTokens != wantTokens || groupCost != wantCost {
		t.Fatalf("totals mismatch: got (%d, %d, %.6f), want (%d, %d, %.6f)",
			groupAgents, groupTokens, groupCost, len(all), wantTokens, wantCost)
	}

	allMatch := uc.Execute(HistoryFilter{Project: "linhtinh"}, testNow)
	for _, g := range allMatch.Groups {
		if g.Ticket == "" && g.AutoOpen {
			t.Fatalf("leadGroup should stay closed when ALL members match project filter")
		}
		if g.Ticket == "QES-143" && !g.AutoOpen {
			t.Fatalf("ticketGroup should auto-open when only SOME members match project filter")
		}
	}

	var csvBuf bytes.Buffer
	if err := uc.ExportCSV(&csvBuf, HistoryFilter{Query: "QES-143"}, testNow); err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	recs, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(csvBuf.String(), utf8BOM))).ReadAll()
	if err != nil {
		t.Fatalf("csv parse: %v", err)
	}
	if len(recs) != 3 || recs[1][4] != "QES-143" || recs[2][4] != "QES-143" {
		t.Fatalf("unexpected CSV ticket rows: %v", recs)
	}
}

func TestHistoryLimitCapsAtMaxLimit(t *testing.T) {
	uc := BuildHistory{Agents: fakeAgents{}, Prices: domain.APIListPrices()}
	page := uc.Execute(HistoryFilter{Limit: HistoryMaxLimit + 250}, testNow)
	if page.Filter.Limit != HistoryMaxLimit {
		t.Fatalf("Filter.Limit = %d, want %d", page.Filter.Limit, HistoryMaxLimit)
	}
}

func TestSanitizeCSVCellGuardsLeadingWhitespaceBeforeFormula(t *testing.T) {
	for _, input := range []string{"\n=1+1", " =1+1", " \t+cmd", "\r\n-2", " @SUM(A1)"} {
		got := SanitizeCSVCell(input)
		if got != "'"+input {
			t.Errorf("SanitizeCSVCell(%q) = %q, want %q", input, got, "'"+input)
		}
	}
	if got := SanitizeCSVCell(" normal text"); got != " normal text" {
		t.Errorf("SanitizeCSVCell(normal) = %q", got)
	}
}
