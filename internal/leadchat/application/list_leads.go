package application

import "slices"

type ListLeads struct {
	Sessions *Sessions
}

func (c ListLeads) Execute() []SessionInfo {
	list := c.Sessions.snapshot()
	infos := make([]SessionInfo, 0, len(list))
	for _, sess := range slices.Backward(list) {
		infos = append(infos, sess.info())
	}
	return infos
}
