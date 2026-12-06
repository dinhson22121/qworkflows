package application

type SubscribeLead struct {
	Sessions *Sessions
}

func (c SubscribeLead) Execute(id string, afterSeq int64) (Subscription, error) {
	sess, err := c.Sessions.lookup(id)
	if err != nil {
		return Subscription{}, err
	}
	return sess.subscribe(afterSeq), nil
}
