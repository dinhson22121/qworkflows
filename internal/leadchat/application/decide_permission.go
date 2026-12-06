package application

type DecidePermission struct {
	Sessions *Sessions
}

func (c DecidePermission) Execute(user, id, requestID string, allow bool) error {
	sess, err := c.Sessions.lookup(id)
	if err != nil {
		return err
	}
	req, claimed := sess.claimPending(requestID)
	if !claimed {
		return ErrUnknownRequest
	}
	c.Sessions.decidePending(sess, req, allow, user)
	return nil
}
