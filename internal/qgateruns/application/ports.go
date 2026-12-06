package application

import (
	"context"

	"github.com/dinhson22121/qworkflows/internal/qgateruns/domain"
)

type RunSource interface {
	ListRuns(ctx context.Context) ([]domain.Run, error)
	GetDetail(ctx context.Context, id int64) (domain.Detail, error)
}
