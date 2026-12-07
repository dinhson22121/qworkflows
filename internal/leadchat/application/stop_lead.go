package application

type StopLead struct {
	Sessions *Sessions
}

func (c StopLead) Execute(user, id string) error {
	sess, err := c.Sessions.lookupOwned(normaliseUser(user), id)
	if err != nil {
		return err
	}
	c.Sessions.stopSession(sess, byUser)
	return nil
}
