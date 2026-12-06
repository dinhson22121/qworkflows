package application

type StopLead struct {
	Sessions *Sessions
}

func (c StopLead) Execute(user, id string) error {
	sess, err := c.Sessions.lookup(id)
	if err != nil {
		return err
	}
	c.Sessions.stopSession(sess, user, byUser)
	return nil
}
