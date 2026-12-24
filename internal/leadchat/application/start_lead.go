package application

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

type StartLead struct {
	Sessions *Sessions
}

func (c StartLead) Execute(ctx context.Context, user, project, model string) (SessionInfo, error) {
	s := c.Sessions
	if err := ctx.Err(); err != nil {
		return SessionInfo{}, err
	}
	if user == "" {
		return SessionInfo{}, ErrUserRequired
	}
	user = normaliseUser(user)
	proj, ok := s.catalog.Find(project)
	if !ok {
		return SessionInfo{}, ErrInvalidProject
	}
	if !slices.Contains(AllowedModels, model) {
		return SessionInfo{}, ErrInvalidModel
	}
	sess := newSession(s.root, s.newID(), user, proj, model, s.clock)
	if err := s.reserve(sess); err != nil {
		sess.cancel()
		return SessionInfo{}, err
	}
	if err := s.launch(sess); err != nil {
		s.release(sess)
		sess.cancel()
		s.notifyListChanged()
		return SessionInfo{}, err
	}
	s.notifyListChanged()
	return sess.info(), nil
}

func (s *Sessions) launch(sess *session) error {
	proc, err := s.launcher.Start(sess.ctx, StartSpec{Dir: sess.dir, Model: sess.model})
	if err != nil {
		return fmt.Errorf("start lead process: %w", err)
	}
	if !sess.attach(proc) {
		return errors.Join(ErrSessionStopped, proc.Close())
	}
	go s.pump(sess, proc.Events())
	return nil
}
