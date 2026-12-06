package application

import (
	agentsdomain "github.com/dinhson22121/qworkflows/internal/agents/domain"
	qgatedomain "github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

var stepKeys = map[string]string{
	qgatedomain.StepPrepare: "prepare",
	qgatedomain.StepTest:    "test",
	qgatedomain.StepReview:  "review",
	qgatedomain.StepGate:    "gate",
}

func inProgressItems(items []qgatedomain.WorkItem) []qgatedomain.WorkItem {
	inProgress := make([]qgatedomain.WorkItem, 0)
	for _, item := range items {
		if !qgatedomain.IsFinalStatus(item.Status) {
			inProgress = append(inProgress, item)
		}
	}
	return inProgress
}

func qgateFamily(item qgatedomain.WorkItem) string {
	return agentsdomain.ModelFamily(item.Model)
}

func qgateAgentCards(items []qgatedomain.WorkItem) []AgentCard {
	cards := make([]AgentCard, 0, len(items))
	for _, item := range items {
		cards = append(cards, AgentCard{
			Type:    qgateType,
			Family:  qgateFamily(item),
			Task:    item.Title,
			Project: item.Repo,
			Source:  SourceQgate,
			Partial: true,
		})
	}
	return cards
}

func qgateAgentRows(items []qgatedomain.WorkItem) []AgentRow {
	rows := make([]AgentRow, 0, len(items))
	for _, item := range items {
		rows = append(rows, AgentRow{
			Type:    qgateType,
			Team:    agentsdomain.TeamQgate,
			Family:  qgateFamily(item),
			Model:   item.Model,
			Task:    item.Title,
			Project: item.Repo,
			Source:  SourceQgate,
		})
	}
	return rows
}

func qgateWorkCards(items []qgatedomain.WorkItem) []WorkCard {
	cards := make([]WorkCard, 0, len(items))
	for _, item := range items {
		cards = append(cards, WorkCard{
			Key:     item.Key,
			Project: item.Repo,
			Source:  SourceQgate,
			Title:   item.Title,
			Branch:  item.Branch,
			Running: true,
			Stages:  qgateStages(item.Steps),
			Place:   placeMount,
			Path:    item.Repo + "@" + item.Branch,
			Cost:    item.CostUSD,
			Partial: true,
		})
	}
	return cards
}

func qgateStages(steps []qgatedomain.Step) []Stage {
	stages := make([]Stage, 0, len(steps))
	for _, step := range steps {
		key, known := stepKeys[step.Name]
		if known {
			stages = append(stages, Stage{Key: key, State: StageState(step.State)})
		}
	}
	return stages
}
