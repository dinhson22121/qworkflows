package api

import (
	"context"
	"time"

	"github.com/dinhson22121/qworkflows/internal/leadchat/application"
	"github.com/dinhson22121/qworkflows/internal/leadchat/domain"
)

type StartUseCase interface {
	Execute(ctx context.Context, user, project, model string) (application.SessionInfo, error)
}

type SendUseCase interface {
	Execute(user, id, text string) error
}

type DecideUseCase interface {
	Execute(user, id, requestID string, allow bool) error
}

type AnswerUseCase interface {
	Execute(user, id, requestID string, answers []domain.QuestionAnswer) error
}

type StopUseCase interface {
	Execute(user, id string) error
}

type ListUseCase interface {
	Execute(user string) []application.SessionInfo
}

type SubscribeUseCase interface {
	Execute(user, id string, afterSeq int64) (application.Subscription, error)
}

type AuditUseCase interface {
	Execute(user string, limit int) application.AuditPage
}

type ProjectsUseCase interface {
	Execute() ([]domain.Project, []string)
}

type TerminalLister interface {
	Execute(now time.Time) []TerminalSession
}

type TerminalSession struct {
	ID       string
	Project  string
	Model    string
	Status   string
	Duration time.Duration
	ParentID string
	Tokens   int64
	Type     string
}
