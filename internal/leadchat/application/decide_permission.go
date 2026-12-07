package application

type DecidePermission struct {
	Sessions *Sessions
}

func (c DecidePermission) Execute(user, id, requestID string, allow bool) error {
	user = normaliseUser(user)
	sess, err := c.Sessions.lookupOwned(user, id)
	if err != nil {
		return err
	}
	req, claimed := sess.claimPending(requestID)
	if !claimed {
		return ErrUnknownRequest
	}
	return c.Sessions.decidePending(sess, req, allow, user)
}
