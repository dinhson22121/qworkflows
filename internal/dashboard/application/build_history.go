package application

import (
	"slices"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	"github.com/dinhson22121/qworkflows/internal/dashboard/domain"
)

const (
	HistoryDefaultLimit     = 50
	HistoryMaxLimit         = 500
	HistoryMaxOpen          = 50
	MaxHistoryIDBytes       = 256
	MaxHistoryQueryRunes    = 100
	HistorySelectedNone     = "none"
	historyGroupPrefix      = "group:"
	historyTicketKeyPrefix  = "ticket:"
	historyBranchKeyPrefix  = "branch:"
	historyProjectSeparator = ", "
)

type HistoryFilter struct {
	Query    string
	Status   string
	Type     string
	Model    string
	Source   string
	Project  string
	Day      string
	Limit    int
	Selected string
	Open     []string
}

type HistoryTokens struct {
	Input         int64
	Output        int64
	CacheRead     int64
	CacheCreation int64
	Total         int64
}

func (t HistoryTokens) Cache() int64 {
	return t.CacheRead + t.CacheCreation
}

type HistoryAgent struct {
	ID             string
	Type           string
	Family         string
	Model          string
	Task           string
	Description    string
	Project        string
	Cwd            string
	Branch         string
	Ticket         string
	Source         string
	Status         string
	FirstSeen      time.Time
	LastActivity   time.Time
	Duration       time.Duration
	Tokens         HistoryTokens
	Cost           float64
	Unpriced       bool
	Matched        bool
	IsLead         bool
	ModelBreakdown []HistoryModelShare
}

type HistoryGroup struct {
	ID              string
	Key             string
	Task            string
	Description     string
	Project         string
	Projects        []string
	Cwd             string
	Branch          string
	Ticket          string
	Sources         []string
	Status          string
	FirstSeen       time.Time
	LastActivity    time.Time
	Duration        time.Duration
	WorkingDuration time.Duration
	Tokens          HistoryTokens
	Cost            float64
	Unpriced        bool
	AgentCount      int
	LeadID          string
	PrimaryType     string
	PrimaryModel    string
	PrimaryFam      string
	Models          []string
	ModelBreakdown  []HistoryModelShare
	Agents          []HistoryAgent
	AutoOpen        bool
	HasMatches      bool
}

type HistorySelection struct {
	IsGroup  bool
	Explicit bool
	Group    HistoryGroup
	Agent    HistoryAgent
}

type HistoryPage struct {
	Filter        HistoryFilter
	Groups        []HistoryGroup
	Selected      *HistorySelection
	TotalSessions int
	TotalGroups   int
	ShownGroups   int
	HasMore       bool
	NextLimit     int
	Types         []string
	Models        []string
	Sources       []string
	Projects      []string
}

type historyOptions struct {
	types         []string
	models        []string
	sources       []string
	projects      []string
	groupIDs      map[string]struct{}
	selectableIDs map[string]struct{}
}

type historyBucket struct {
	key     string
	ticket  string
	project string
	branch  string
	agents  []agentsapp.Summary
}

type BuildHistory struct {
	Agents AgentLister
	Prices domain.PriceList
}

func (b BuildHistory) Execute(raw HistoryFilter, now time.Time) HistoryPage {
	all := onDay(b.Agents.Execute(now), domain.ValidDay(raw.Day))
	buckets := groupHistoryAgents(all)
	opts := collectHistoryOptions(all, buckets)
	filter := normalizeHistoryFilter(raw, opts)

	groups := b.buildFilteredGroups(buckets, filter)
	totalGroups := len(groups)
	selected := resolveHistorySelection(groups, filter.Selected)
	b.describeModels(selected, all)

	limit := min(filter.Limit, totalGroups)
	shown := groups[:limit]
	hasMore := totalGroups > limit && limit < HistoryMaxLimit
	nextLimit := min(limit+HistoryDefaultLimit, HistoryMaxLimit)

	return HistoryPage{
		Filter:        filter,
		Groups:        shown,
		Selected:      selected,
		TotalSessions: len(all),
		TotalGroups:   totalGroups,
		ShownGroups:   len(shown),
		HasMore:       hasMore,
		NextLimit:     nextLimit,
		Types:         opts.types,
		Models:        opts.models,
		Sources:       opts.sources,
		Projects:      opts.projects,
	}
}

func onDay(all []agentsapp.Summary, day string) []agentsapp.Summary {
	if day == "" {
		return all
	}
	scoped := slices.Clone(all)
	for i := range scoped {
		scoped[i].Usage = scoped[i].UsageByDay[day]
		var total agentsapp.TokenUsage
		for _, usage := range scoped[i].Usage {
			total = total.Add(usage)
		}
		scoped[i].Tokens = total
	}
	return scoped
}

func collectHistoryOptions(all []agentsapp.Summary, buckets []historyBucket) historyOptions {
	groupIDs, selectableIDs := collectHistoryIDs(all, buckets)
	return historyOptions{
		types:         distinctSorted(all, func(a agentsapp.Summary) string { return agentType(a) }),
		models:        distinctSorted(all, func(a agentsapp.Summary) string { return a.Model }),
		sources:       distinctSorted(all, func(a agentsapp.Summary) string { return sourceOf(a) }),
		projects:      distinctSorted(all, func(a agentsapp.Summary) string { return a.Project }),
		groupIDs:      groupIDs,
		selectableIDs: selectableIDs,
	}
}

func collectHistoryIDs(all []agentsapp.Summary, buckets []historyBucket) (map[string]struct{}, map[string]struct{}) {
	groupIDs := make(map[string]struct{})
	selectableIDs := make(map[string]struct{}, len(all))
	for _, a := range all {
		selectableIDs[a.ID] = struct{}{}
	}
	for _, bucket := range buckets {
		id := bucket.agents[0].ID
		if len(bucket.agents) > 1 {
			id = historyGroupPrefix + bucket.key
		}
		groupIDs[id] = struct{}{}
		selectableIDs[id] = struct{}{}
	}
	return groupIDs, selectableIDs
}

func normalizeHistoryFilter(raw HistoryFilter, opts historyOptions) HistoryFilter {
	status := strings.ToLower(strings.TrimSpace(raw.Status))
	if status != agentsapp.StatusRunning && status != agentsapp.StatusFinished {
		status = ""
	}
	limit := raw.Limit
	if limit < 1 {
		limit = HistoryDefaultLimit
	}
	if limit > HistoryMaxLimit {
		limit = HistoryMaxLimit
	}
	return HistoryFilter{
		Query:    truncateRunes(strings.TrimSpace(raw.Query), MaxHistoryQueryRunes),
		Status:   status,
		Type:     allowOption(raw.Type, opts.types),
		Model:    allowOption(raw.Model, opts.models),
		Source:   allowOption(raw.Source, opts.sources),
		Project:  allowOption(raw.Project, opts.projects),
		Day:      domain.ValidDay(raw.Day),
		Limit:    limit,
		Selected: knownSelection(strings.TrimSpace(raw.Selected), opts.selectableIDs),
		Open:     cleanOpenList(raw.Open, opts.groupIDs),
	}
}

func knownSelection(selected string, known map[string]struct{}) string {
	if selected == HistorySelectedNone {
		return selected
	}
	if _, ok := known[selected]; !ok {
		return ""
	}
	return selected
}

func allowOption(raw string, allowed []string) string {
	val := strings.TrimSpace(raw)
	if val != "" && !slices.Contains(allowed, val) {
		return ""
	}
	return val
}

func cleanOpenList(open []string, knownGroups map[string]struct{}) []string {
	seen := make(map[string]struct{}, min(len(open), HistoryMaxOpen))
	var out []string
	for _, id := range open {
		if len(out) == HistoryMaxOpen {
			break
		}
		trimmed := strings.TrimSpace(id)
		if _, dup := seen[trimmed]; dup || len(trimmed) > MaxHistoryIDBytes {
			continue
		}
		if _, ok := knownGroups[trimmed]; !ok {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func historyAgentTicket(a agentsapp.Summary) string {
	if ticket := domain.TicketKey(a.Branch); ticket != "" {
		return ticket
	}
	if a.Kind != agentsapp.KindLead {
		return domain.TicketKeyFromPrefix(a.Description)
	}
	return ""
}

func groupHistoryAgents(all []agentsapp.Summary) []historyBucket {
	agentByID := agentsByID(all)
	indexByKey := make(map[string]int, len(all))
	buckets := make([]historyBucket, 0, len(all))
	for _, agent := range all {
		key, ticket, owner := historyGroupKey(agent, agentByID)
		idx, seen := indexByKey[key]
		if !seen {
			idx = len(buckets)
			indexByKey[key] = idx
			buckets = append(buckets, historyBucket{
				key:     key,
				ticket:  ticket,
				project: owner.Project,
				branch:  owner.Branch,
			})
		}
		if buckets[idx].branch == "" && agent.Branch != "" {
			buckets[idx].branch = agent.Branch
		}
		buckets[idx].agents = append(buckets[idx].agents, agent)
	}
	return buckets
}

func historyGroupKey(agent agentsapp.Summary, agentByID map[string]agentsapp.Summary) (string, string, agentsapp.Summary) {
	if ticket := historyAgentTicket(agent); ticket != "" {
		return historyTicketKeyPrefix + agent.Sandbox + groupKeySeparator + ticket, ticket, agent
	}
	owner := workOwner(agent, agentByID)
	if owner.Branch != "" {
		if ticket := domain.TicketKey(owner.Branch); ticket != "" {
			return historyTicketKeyPrefix + owner.Sandbox + groupKeySeparator + ticket, ticket, owner
		}
		return historyBranchKeyPrefix + owner.Sandbox + groupKeySeparator + owner.Project + groupKeySeparator + owner.Branch, "", owner
	}
	return sessionKeyPrefix + firstNonEmpty(owner.ParentID, owner.ID), "", owner
}

func (b BuildHistory) buildFilteredGroups(buckets []historyBucket, filter HistoryFilter) []HistoryGroup {
	filtering := hasActiveHistoryFilter(filter)
	query := strings.ToLower(filter.Query)

	groups := make([]HistoryGroup, 0, len(buckets))
	for _, bucket := range buckets {
		hg := b.buildHistoryGroup(bucket, filter, query, filtering)
		if filtering && !hg.HasMatches {
			continue
		}
		groups = append(groups, hg)
	}
	slices.SortStableFunc(groups, compareHistoryGroups)
	return groups
}

func (b BuildHistory) buildHistoryGroup(
	bucket historyBucket,
	filter HistoryFilter,
	query string,
	filtering bool,
) HistoryGroup {
	ordered := slices.Clone(bucket.agents)
	slices.SortStableFunc(ordered, compareGroupMembers)

	agents := make([]HistoryAgent, 0, len(ordered))
	var tokens HistoryTokens
	var cost float64
	var unpriced, running bool
	matchCount := 0

	for _, a := range ordered {
		matched := filtering && matchesHistoryAgent(a, bucket.ticket, bucket.branch, filter, query)
		ha := buildHistoryAgent(a, bucket.ticket, b.Prices, matched)
		agents = append(agents, ha)
		tokens = addHistoryTokens(tokens, ha.Tokens)
		cost += ha.Cost
		unpriced = unpriced || ha.Unpriced
		running = running || ha.Status == agentsapp.StatusRunning
		if matched {
			matchCount++
		}
	}

	primary := agents[0]
	id := primary.ID
	if len(agents) > 1 {
		id = historyGroupPrefix + bucket.key
	}
	status := agentsapp.StatusFinished
	if running {
		status = agentsapp.StatusRunning
	}
	firstSeen, lastAct, dur := groupTimeMetrics(ordered)
	projects := distinctSorted(ordered, func(a agentsapp.Summary) string { return a.Project })
	projectLabel := strings.Join(projects, historyProjectSeparator)
	if projectLabel == "" {
		projectLabel = firstNonEmpty(bucket.project, primary.Project)
	}
	partialMatch := filtering && matchCount > 0 && matchCount < len(agents)
	autoOpen := len(agents) > 1 && (partialMatch || slices.Contains(filter.Open, id))

	return HistoryGroup{
		ID:              id,
		Key:             bucket.key,
		Task:            groupTaskTitle(bucket.ticket, primary, bucket.branch, projectLabel),
		Description:     firstNonEmpty(primary.Description, primary.Task),
		Project:         projectLabel,
		Projects:        projects,
		Cwd:             historyRepresentativeCwd(ordered),
		Branch:          firstNonEmpty(bucket.branch, primary.Branch),
		Ticket:          bucket.ticket,
		Sources:         sourcesOf(ordered),
		Status:          status,
		FirstSeen:       firstSeen,
		LastActivity:    lastAct,
		Duration:        dur,
		WorkingDuration: sumWorkingDuration(ordered),
		Tokens:          tokens,
		Cost:            cost,
		Unpriced:        unpriced,
		AgentCount:      len(agents),
		LeadID:          primary.ID,
		PrimaryType:     primary.Type,
		PrimaryModel:    primary.Model,
		PrimaryFam:      primary.Family,
		Models:          distinctSorted(ordered, func(a agentsapp.Summary) string { return a.Model }),
		Agents:          agents,
		AutoOpen:        autoOpen,
		HasMatches:      matchCount > 0,
	}
}

func buildHistoryAgent(a agentsapp.Summary, groupTicket string, prices domain.PriceList, matched bool) HistoryAgent {
	ticket := firstNonEmpty(historyAgentTicket(a), groupTicket)
	return HistoryAgent{
		ID:           a.ID,
		Type:         agentType(a),
		Family:       a.ModelFamily,
		Model:        a.Model,
		Task:         agentTask(a),
		Description:  a.Description,
		Project:      a.Project,
		Cwd:          a.Cwd,
		Branch:       a.Branch,
		Ticket:       ticket,
		Source:       sourceOf(a),
		Status:       a.Status,
		FirstSeen:    a.FirstSeen,
		LastActivity: a.LastActivity,
		Duration:     a.Duration,
		Tokens:       tokensOf(a),
		Cost:         agentCost(a, prices),
		Unpriced:     agentHasUnpriced(a, prices),
		Matched:      matched,
		IsLead:       a.Kind == agentsapp.KindLead,
	}
}

func tokensOf(a agentsapp.Summary) HistoryTokens {
	return HistoryTokens{
		Input:         a.Tokens.Input,
		Output:        a.Tokens.Output,
		CacheRead:     a.Tokens.CacheRead,
		CacheCreation: a.Tokens.CacheCreation,
		Total:         a.Tokens.Total(),
	}
}

func addHistoryTokens(a, b HistoryTokens) HistoryTokens {
	return HistoryTokens{
		Input:         a.Input + b.Input,
		Output:        a.Output + b.Output,
		CacheRead:     a.CacheRead + b.CacheRead,
		CacheCreation: a.CacheCreation + b.CacheCreation,
		Total:         a.Total + b.Total,
	}
}

func agentHasUnpriced(a agentsapp.Summary, prices domain.PriceList) bool {
	return len(agentUnpricedModels(a, prices)) > 0
}

func agentUnpricedModels(a agentsapp.Summary, prices domain.PriceList) []string {
	if len(a.Usage) > 0 {
		var models []string
		for rate, usage := range a.Usage {
			name := usageModelName(rate.Model, a.Model)
			if name != "" && usage.Total() > 0 && !prices.Has(name) {
				models = append(models, name)
			}
		}
		return models
	}
	if a.Tokens.Total() > 0 && a.Model != "" && !prices.Has(a.Model) {
		return []string{a.Model}
	}
	return nil
}

func groupTimeMetrics(agents []agentsapp.Summary) (time.Time, time.Time, time.Duration) {
	if len(agents) == 1 {
		return agents[0].FirstSeen, agents[0].LastActivity, agents[0].Duration
	}
	var earliest, latest time.Time
	var maxDur time.Duration
	for _, a := range agents {
		if !a.FirstSeen.IsZero() && (earliest.IsZero() || a.FirstSeen.Before(earliest)) {
			earliest = a.FirstSeen
		}
		if !a.LastActivity.IsZero() && a.LastActivity.After(latest) {
			latest = a.LastActivity
		}
		maxDur = max(maxDur, a.Duration)
	}
	if !earliest.IsZero() && !latest.IsZero() && !latest.Before(earliest) {
		return earliest, latest, latest.Sub(earliest)
	}
	return earliest, latest, maxDur
}

func groupTaskTitle(ticket string, primary HistoryAgent, branch, project string) string {
	if ticket != "" {
		rest := domain.StripTicketPrefix(primary.Task, ticket)
		if rest == "" || strings.EqualFold(rest, project) || strings.EqualFold(rest, branch) {
			return ticket
		}
		return ticket + " " + rest
	}
	return firstNonEmpty(primary.Task, branch, project)
}

func compareGroupMembers(a, b agentsapp.Summary) int {
	aLead := a.Kind == agentsapp.KindLead
	bLead := b.Kind == agentsapp.KindLead
	if aLead != bLead {
		if aLead {
			return -1
		}
		return 1
	}
	return compareHistoryAgents(a, b)
}

func compareHistoryGroups(a, b HistoryGroup) int {
	if order := b.LastActivity.Compare(a.LastActivity); order != 0 {
		return order
	}
	return strings.Compare(a.ID, b.ID)
}

func compareHistoryAgents(a, b agentsapp.Summary) int {
	if order := b.LastActivity.Compare(a.LastActivity); order != 0 {
		return order
	}
	return strings.Compare(a.ID, b.ID)
}

func hasActiveHistoryFilter(f HistoryFilter) bool {
	return f.Query != "" || f.Status != "" || f.Type != "" || f.Model != "" || f.Source != "" || f.Project != "" || f.Day != ""
}

func matchesHistoryAgent(a agentsapp.Summary, groupTicket, groupBranch string, f HistoryFilter, query string) bool {
	if f.Status != "" && a.Status != f.Status {
		return false
	}
	if f.Type != "" && strings.TrimSpace(agentType(a)) != f.Type {
		return false
	}
	if f.Model != "" && strings.TrimSpace(a.Model) != f.Model {
		return false
	}
	if f.Source != "" && strings.TrimSpace(sourceOf(a)) != f.Source {
		return false
	}
	if f.Project != "" && strings.TrimSpace(a.Project) != f.Project {
		return false
	}
	if f.Day != "" && !usedTokensOn(a, f.Day) {
		return false
	}
	if query == "" {
		return true
	}
	return matchesHistoryQuery(a, groupTicket, groupBranch, query)
}

func usedTokensOn(a agentsapp.Summary, day string) bool {
	for _, usage := range a.UsageByDay[day] {
		if usage.Total() > 0 {
			return true
		}
	}
	return false
}

func matchesHistoryQuery(a agentsapp.Summary, groupTicket, groupBranch, query string) bool {
	haystacks := []string{
		agentTask(a),
		a.Project,
		historyAgentTicket(a),
		groupTicket,
		a.Branch,
		groupBranch,
		a.ID,
		agentType(a),
	}
	for _, value := range haystacks {
		if value != "" && strings.Contains(strings.ToLower(value), query) {
			return true
		}
	}
	return false
}

func resolveHistorySelection(groups []HistoryGroup, selected string) *HistorySelection {
	if selected == HistorySelectedNone || len(groups) == 0 {
		return nil
	}
	if selected == "" {
		return selectionForGroup(groups[0], false)
	}
	for i := range groups {
		if groups[i].ID == selected {
			return selectionForGroup(groups[i], true)
		}
		for _, ag := range groups[i].Agents {
			if ag.ID == selected {
				if groups[i].AgentCount > 1 {
					groups[i].AutoOpen = true
				}
				return &HistorySelection{IsGroup: false, Explicit: true, Group: groups[i], Agent: ag}
			}
		}
	}
	return nil
}

func selectionForGroup(g HistoryGroup, explicit bool) *HistorySelection {
	if g.AgentCount == 1 && len(g.Agents) == 1 {
		return &HistorySelection{IsGroup: false, Explicit: explicit, Group: g, Agent: g.Agents[0]}
	}
	return &HistorySelection{IsGroup: true, Explicit: explicit, Group: g}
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
