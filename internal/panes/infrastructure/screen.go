package infrastructure

import (
	"context"

	"github.com/dinhson22121/qworkflows/internal/panes/application"
	"github.com/dinhson22121/qworkflows/internal/panes/domain"
)

type Screen struct {
	Tmux Tmux
}

func (s Screen) Capture(ctx context.Context, target domain.Target) (application.Capture, error) {
	if !paneIDPattern.MatchString(target.PaneID) {
		return application.Capture{}, application.ErrNotFound
	}
	text, err := s.Tmux.run(ctx, nil, "capture-pane", printFlag, "-J", targetFlag, target.PaneID)
	if err != nil {
		return application.Capture{}, application.ErrUnavailable
	}
	width, err := s.Tmux.query(ctx, target.PaneID, paneWidthQuery)
	if err != nil {
		return application.Capture{}, application.ErrUnavailable
	}
	return application.Capture{Text: string(text), Columns: parseWidth(width)}, nil
}
