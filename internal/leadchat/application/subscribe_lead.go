package application

type SubscribeLead struct {
	Sessions *Sessions
}

func (c SubscribeLead) Execute(user, id string, afterSeq int64) (Subscription, error) {
	sess, err := c.Sessions.lookupOwned(normaliseUser(user), id)
	if err != nil {
		return Subscription{}, err
	}
	return sess.subscribe(afterSeq), nil
}
