package application

import (
	"slices"

	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

type ListProjects struct {
	Sessions *Sessions
}

func (c ListProjects) Execute() (projects []domain.Project, models []string) {
	return c.Sessions.catalog.Projects(), slices.Clone(AllowedModels)
}
