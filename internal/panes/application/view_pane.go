package application

import "context"

type ViewPane struct {
	Ports
}

func (v ViewPane) Execute(ctx context.Context, sessionID string) (PaneView, error) {
	target, err := v.Locator.Find(ctx, sessionID)
	if err != nil {
		return PaneView{}, err
	}
	raw, err := v.Screen.Capture(ctx, target)
	if err != nil {
		return PaneView{}, err
	}
	return viewOf(target, raw, v.Redact, v.Writable), nil
}
