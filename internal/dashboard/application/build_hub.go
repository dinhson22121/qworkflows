package application

import (
	"slices"
	"strings"
	"time"

	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
)

const (
	maxHubSubagents = 4
	maxHubSteps     = 4
	maxHubRunning   = 3
	maxHubConsole   = 4
)

type Hub struct {
	Works  []Work
	Latest string
	Last   *LastWork
}

type Work struct {
	Key          string
	Task         string
	Project      string
	Ticket       string
	Lead         *GraphNode
	Subagents    []GraphNode
	Hidden       int
	Steps        []Step
	Console      []ConsoleLine
	atWork       bool
	firstSeen    time.Time
	lastActivity time.Time
}

type Step struct {
	At       time.Time
	Type     string
	Running  bool
	Kind     FeedKind
	Activity string
	Text     string
}

type LastWork struct {
	ID      string
	Task    string
	Project string
	At      time.Time
}

func (h Hub) Select(key string) (*Work, int) {
	for _, wanted := range []string{key, h.Latest} {
		index := slices.IndexFunc(h.Works, func(work Work) bool { return work.Key == wanted })
		if index >= 0 {
			return &h.Works[index], index
		}
	}
	return nil, 0
}

type hubIndex struct {
	all      []agentsapp.Summary
	byID     map[string]agentsapp.Summary
	children map[string][]agentsapp.Summary
}

func newHubIndex(all []agentsapp.Summary) hubIndex {
	index := hubIndex{all: all, byID: agentsByID(all), children: make(map[string][]agentsapp.Summary)}
	for _, agent := range all {
		if isSubagent(agent) && agent.ParentID != "" {
			index.children[agent.ParentID] = append(index.children[agent.ParentID], agent)
		}
	}
	return index
}

func (b BuildOverview) hub(all []agentsapp.Summary, now time.Time) Hub {
	history := BuildHistory{Prices: b.Prices}
	buckets := groupHistoryAgents(all)
	running := slices.DeleteFunc(slices.Clone(buckets), func(bucket historyBucket) bool {
		return !slices.ContainsFunc(bucket.agents, isRunning)
	})
	if len(running) == 0 {
		return Hub{Last: history.lastWork(buckets)}
	}
	index := newHubIndex(all)
	covered := coveredLeads(running)
	var works []Work
	for _, bucket := range running {
		if !isCovered(bucket, covered) {
			works = append(works, history.work(index, bucket, now))
		}
	}
	slices.SortStableFunc(works, compareWorks)
	return Hub{Works: works, Latest: latestWork(works)}
}

func coveredLeads(running []historyBucket) map[string]bool {
	covered := make(map[string]bool)
	for _, bucket := range running {
		for _, agent := range bucket.agents {
			if isSubagent(agent) && isRunning(agent) {
				covered[agent.ParentID] = true
			}
		}
	}
	return covered
}

func isCovered(bucket historyBucket, covered map[string]bool) bool {
	return !slices.ContainsFunc(bucket.agents, func(agent agentsapp.Summary) bool {
		return !isLead(agent) || !covered[agent.ID]
	})
}

func (b BuildHistory) lastWork(buckets []historyBucket) *LastWork {
	var last *historyBucket
	var at time.Time
	for i := range buckets {
		if newest, ok := latestAgent(buckets[i].agents, func(agentsapp.Summary) bool { return true }); ok && newest.LastActivity.After(at) {
			last, at = &buckets[i], newest.LastActivity
		}
	}
	if last == nil {
		return nil
	}
	group := b.buildHistoryGroup(*last, HistoryFilter{}, "", false)
	return &LastWork{ID: group.ID, Task: group.Task, Project: group.Project, At: at}
}

func (b BuildHistory) work(index hubIndex, bucket historyBucket, now time.Time) Work {
	group := b.buildHistoryGroup(bucket, HistoryFilter{}, "", false)
	lead, hasLead := index.leadOf(bucket)
	subs := index.subagentsOf(bucket, lead, hasLead, now)
	shown := subs[:min(len(subs), maxHubSubagents)]
	work := Work{
		Key:       bucket.key,
		Task:      group.Task,
		Project:   group.Project,
		Ticket:    group.Ticket,
		Hidden:    len(subs) - len(shown),
		firstSeen: group.FirstSeen,
	}
	members := append([]agentsapp.Summary{}, shown...)
	if hasLead {
		node := graphNode(lead)
		work.Lead = &node
		members = append(members, lead)
	}
	for _, sub := range shown {
		work.Subagents = append(work.Subagents, graphNode(sub))
	}
	work.fill(members, now)
	return work
}

func (w *Work) fill(members []agentsapp.Summary, now time.Time) {
	running := filterAgents(members, isRunning)
	atWork, isBusy := latestAgent(running, isAtWork)
	w.atWork = isBusy
	w.lastActivity = atWork.LastActivity
	if !isBusy {
		newest, _ := latestAgent(members, func(agentsapp.Summary) bool { return true })
		w.lastActivity = newest.LastActivity
	}
	w.Steps = buildSteps(members, running, now)
	w.Console = lastLines(buildConsole(running), maxHubConsole)
}

func (index hubIndex) leadOf(bucket historyBucket) (agentsapp.Summary, bool) {
	leads := filterAgents(bucket.agents, isLead)
	if len(leads) > 0 {
		slices.SortStableFunc(leads, compareByRelevance)
		return leads[0], true
	}
	members := slices.Clone(bucket.agents)
	slices.SortStableFunc(members, compareByRelevance)
	lead, ok := index.byID[members[0].ParentID]
	return lead, ok && isLead(lead)
}

func (index hubIndex) subagentsOf(bucket historyBucket, lead agentsapp.Summary, hasLead bool, now time.Time) []agentsapp.Summary {
	subs := filterAgents(bucket.agents, func(agent agentsapp.Summary) bool { return !isLead(agent) })
	if len(subs) == 0 && hasLead {
		subs = index.children[lead.ID]
	}
	cutoff := now.Add(-graphWindow)
	visible := filterAgents(subs, func(agent agentsapp.Summary) bool { return isGraphVisible(agent, cutoff) })
	slices.SortStableFunc(visible, compareByRelevance)
	return visible
}

func buildSteps(members, running []agentsapp.Summary, now time.Time) []Step {
	var current []Step
	for _, agent := range running {
		if isAtWork(agent) {
			current = append(current, runningStep(agent))
		}
	}
	slices.SortStableFunc(current, compareSteps)
	current = current[max(len(current)-maxHubRunning, 0):]
	var done []Step
	for _, entry := range buildFeed(members, now) {
		done = append(done, Step{At: entry.At, Type: entry.Type, Kind: entry.Kind, Text: entry.Text})
	}
	steps := append(done[:min(len(done), maxHubSteps-len(current))], current...)
	slices.SortStableFunc(steps, compareSteps)
	return steps
}

func runningStep(agent agentsapp.Summary) Step {
	at := agent.Activity.Since
	if at.IsZero() {
		at = agent.LastActivity
	}
	return Step{At: at, Type: agentType(agent), Running: true, Activity: agent.Activity.Kind, Text: agentTask(agent)}
}

func compareSteps(a, b Step) int {
	return a.At.Compare(b.At)
}

func compareWorks(a, b Work) int {
	if order := a.firstSeen.Compare(b.firstSeen); order != 0 {
		return order
	}
	return strings.Compare(a.Key, b.Key)
}

func latestWork(works []Work) string {
	best := slices.MaxFunc(works, func(a, b Work) int {
		if a.atWork != b.atWork {
			if a.atWork {
				return 1
			}
			return -1
		}
		return a.lastActivity.Compare(b.lastActivity)
	})
	return best.Key
}

func watchedProjects(running []agentsapp.Summary) []string {
	var projects []string
	for _, agent := range filterAgents(running, isAtWork) {
		if agent.Project != "" && !slices.Contains(projects, agent.Project) {
			projects = append(projects, agent.Project)
		}
	}
	slices.Sort(projects)
	return projects
}

func latestEvent(all []agentsapp.Summary, now time.Time) *FeedEntry {
	feed := buildFeed(filterRecent(all, now), now)
	if len(feed) == 0 {
		return nil
	}
	return &feed[0]
}
