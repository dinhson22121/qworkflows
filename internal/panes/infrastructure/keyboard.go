package infrastructure

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/dinhson22121/qworkflows/internal/panes/application"
	"github.com/dinhson22121/qworkflows/internal/panes/domain"
)

const (
	bufferNameBytes  = 8
	bufferNamePrefix = "qw-"
)

var tmuxKeyNames = map[domain.Key]string{
	domain.KeyEscape: "Escape",
	domain.KeyEnter:  "Enter",
	domain.KeyUp:     "Up",
	domain.KeyDown:   "Down",
	domain.KeyTab:    "Tab",
}

type Keyboard struct {
	Tmux Tmux
}

func (k Keyboard) Paste(ctx context.Context, target domain.Target, text string) error {
	if !validTarget(target) {
		return application.ErrNotFound
	}
	if err := k.Tmux.requireIdle(ctx, target); err != nil {
		return err
	}
	buffer, err := newBufferName()
	if err != nil {
		return application.ErrUnavailable
	}
	clean := domain.StripControls(text)
	if _, err := k.Tmux.run(ctx, strings.NewReader(clean), "load-buffer", "-b", buffer, "-"); err != nil {
		return application.ErrUnavailable
	}
	pasted, err := k.Tmux.guarded(ctx, target, "paste-buffer -p -r -d -b "+buffer+" -t "+target.PaneID, "delete-buffer -b "+buffer)
	if err != nil {
		return err
	}
	if !pasted {
		return application.ErrNotFound
	}
	return nil
}

func (k Keyboard) Press(ctx context.Context, target domain.Target, key domain.Key) error {
	name, ok := tmuxKeyNames[key]
	if !ok && key.IsChoice() {
		name, ok = string(key), true
	}
	if !ok || !validTarget(target) {
		return application.ErrKeyNotAllowed
	}
	if err := k.Tmux.requireIdle(ctx, target); err != nil {
		return err
	}
	return k.send(ctx, target, name)
}

func (k Keyboard) send(ctx context.Context, target domain.Target, name string) error {
	sent, err := k.Tmux.guarded(ctx, target, "send-keys -t "+target.PaneID+" "+name, "")
	if err != nil {
		return err
	}
	if !sent {
		return application.ErrNotFound
	}
	return nil
}

func newBufferName() (string, error) {
	buf := make([]byte, bufferNameBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return bufferNamePrefix + hex.EncodeToString(buf), nil
}
