package application

import "slices"

type ListLeads struct {
	Sessions *Sessions
}

func (c ListLeads) Execute(user string) []SessionInfo {
	defer c.Sessions.notifyListChanged()
	user = normaliseUser(user)
	list := c.Sessions.snapshot()
	infos := make([]SessionInfo, 0, len(list))
	for _, sess := range slices.Backward(list) {
		if sess.isOwnedBy(user) {
			infos = append(infos, sess.info())
		}
	}
	return infos
}
