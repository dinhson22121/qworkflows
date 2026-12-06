package application

import (
	"slices"
	"time"

	"github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

type Snapshot struct {
	Items     []domain.WorkItem
	Connected bool
	UpdatedAt time.Time
}

func (s Snapshot) clone() Snapshot {
	items := make([]domain.WorkItem, len(s.Items))
	for i, item := range s.Items {
		item.Steps = slices.Clone(item.Steps)
		items[i] = item
	}
	return Snapshot{Items: items, Connected: s.Connected, UpdatedAt: s.UpdatedAt}
}
