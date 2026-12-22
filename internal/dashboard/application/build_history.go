package application

import (
	"slices"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

const (
	HistoryPageSize      = 25
	MaxHistoryQueryRunes = 100
)

type HistoryFilter struct {
	Query   string
	Status  string
	Team    string
	Project string
	Page    int
}

type HistoryRow struct {
	ID           string
	Type         string
	Team         string
	Family       string
	Model        string
	Task         string
	Project      string
	Source       string
	Status       string
	LastActivity time.Time
	Duration     time.Duration
	Tokens       int64
	Cost         float64
}

type HistoryPage struct {
	Filter       HistoryFilter
	Rows         []HistoryRow
	TotalKnown   int
	TotalMatched int
	Page         int
	TotalPages   int
	Teams        []string
	Projects     []string
}

type BuildHistory struct {
	Agents AgentLister
	Prices domain.PriceList
}

func (b BuildHistory) Execute(raw HistoryFilter, now time.Time) HistoryPage {
	all := b.Agents.Execute(now)
	teams := distinctSorted(all, func(a agentsapp.Summary) string { return a.Team })
	projects := distinctSorted(all, func(a agentsapp.Summary) string { return a.Project })
	filter := normalizeHistoryFilter(raw, teams, projects)

	ordered := slices.Clone(all)
	slices.SortStableFunc(ordered, compareHistoryAgents)

	matched := make([]agentsapp.Summary, 0, len(ordered))
	query := strings.ToLower(filter.Query)
	for _, agent := range ordered {
		if matchesHistoryFilter(agent, filter, query) {
			matched = append(matched, agent)
		}
	}

	totalMatched := len(matched)
	totalPages := max(1, (totalMatched+HistoryPageSize-1)/HistoryPageSize)
	page := min(filter.Page, totalPages)
	filter.Page = page

	start := (page - 1) * HistoryPageSize
	end := min(start+HistoryPageSize, totalMatched)
	rows := make([]HistoryRow, 0, max(0, end-start))
	if start < totalMatched {
		for _, agent := range matched[start:end] {
			rows = append(rows, historyRow(agent, b.Prices))
		}
	}

	return HistoryPage{
		Filter:       filter,
		Rows:         rows,
		TotalKnown:   len(all),
		TotalMatched: totalMatched,
		Page:         page,
		TotalPages:   totalPages,
		Teams:        teams,
		Projects:     projects,
	}
}

func normalizeHistoryFilter(raw HistoryFilter, teams, projects []string) HistoryFilter {
	query := truncateRunes(strings.TrimSpace(raw.Query), MaxHistoryQueryRunes)
	status := strings.ToLower(strings.TrimSpace(raw.Status))
	if status != agentsapp.StatusRunning && status != agentsapp.StatusFinished {
		status = ""
	}
	team := strings.TrimSpace(raw.Team)
	if team != "" && !slices.Contains(teams, team) {
		team = ""
	}
	project := strings.TrimSpace(raw.Project)
	if project != "" && !slices.Contains(projects, project) {
		project = ""
	}
	page := raw.Page
	if page < 1 {
		page = 1
	}
	return HistoryFilter{
		Query:   query,
		Status:  status,
		Team:    team,
		Project: project,
		Page:    page,
	}
}

func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

func distinctSorted(agents []agentsapp.Summary, field func(agentsapp.Summary) string) []string {
	seen := make(map[string]struct{}, len(agents))
	values := make([]string, 0, len(agents))
	for _, agent := range agents {
		v := strings.TrimSpace(field(agent))
		if v == "" {
			continue
		}
		if _, ok := seen[v]; !ok {
			seen[v] = struct{}{}
			values = append(values, v)
		}
	}
	slices.Sort(values)
	return values
}

func compareHistoryAgents(a, b agentsapp.Summary) int {
	if order := b.LastActivity.Compare(a.LastActivity); order != 0 {
		return order
	}
	return strings.Compare(a.ID, b.ID)
}

func matchesHistoryFilter(agent agentsapp.Summary, filter HistoryFilter, query string) bool {
	if filter.Status != "" && agent.Status != filter.Status {
		return false
	}
	if filter.Team != "" && strings.TrimSpace(agent.Team) != filter.Team {
		return false
	}
	if filter.Project != "" && strings.TrimSpace(agent.Project) != filter.Project {
		return false
	}
	if query == "" {
		return true
	}
	task := agentsapp.Redact(agentTask(agent))
	haystacks := []string{
		agentType(agent),
		task,
		agent.Project,
		agent.Branch,
		agent.ID,
	}
	for _, value := range haystacks {
		if strings.Contains(strings.ToLower(value), query) {
			return true
		}
	}
	return false
}

func historyRow(agent agentsapp.Summary, prices domain.PriceList) HistoryRow {
	return HistoryRow{
		ID:           agent.ID,
		Type:         agentType(agent),
		Team:         agent.Team,
		Family:       agent.ModelFamily,
		Model:        agent.Model,
		Task:         agentsapp.Redact(agentTask(agent)),
		Project:      agent.Project,
		Source:       sourceOf(agent),
		Status:       agent.Status,
		LastActivity: agent.LastActivity,
		Duration:     agent.Duration,
		Tokens:       agent.Tokens.Total(),
		Cost:         agentCost(agent, prices),
	}
}
