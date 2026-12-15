package application

import (
	agentsapp "github.com/dinhson22121/qworkflows/internal/agents/application"
	qgateapp "github.com/dinhson22121/qworkflows/internal/qgateruns/application"
)

var stepKeys = map[string]string{
	qgateapp.StepPrepare: "prepare",
	qgateapp.StepTest:    "test",
	qgateapp.StepReview:  "review",
	qgateapp.StepGate:    "gate",
}

func inProgressItems(items []qgateapp.WorkItem) []qgateapp.WorkItem {
	inProgress := make([]qgateapp.WorkItem, 0)
	for _, item := range items {
		if !qgateapp.IsFinalStatus(item.Status) {
			inProgress = append(inProgress, item)
		}
	}
	return inProgress
}

func qgateFamily(item qgateapp.WorkItem) string {
	return agentsapp.ModelFamily(item.Model)
}

func qgateAgentCards(items []qgateapp.WorkItem) []AgentCard {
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

func qgateAgentRows(items []qgateapp.WorkItem) []AgentRow {
	rows := make([]AgentRow, 0, len(items))
	for _, item := range items {
		rows = append(rows, AgentRow{
			Type:    qgateType,
			Team:    agentsapp.TeamQgate,
			Family:  qgateFamily(item),
			Model:   item.Model,
			Task:    item.Title,
			Project: item.Repo,
			Source:  SourceQgate,
		})
	}
	return rows
}

func qgateWorkCards(items []qgateapp.WorkItem) []WorkCard {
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

func qgateStages(steps []qgateapp.Step) []Stage {
	stages := make([]Stage, 0, len(steps))
	for _, step := range steps {
		key, known := stepKeys[step.Name]
		if known {
			stages = append(stages, Stage{Key: key, State: StageState(step.State)})
		}
	}
	return stages
}
