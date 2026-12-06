package application

type ListWorkItems struct {
	Store *Store
}

func (l ListWorkItems) Execute() Snapshot {
	return l.Store.Get()
}
