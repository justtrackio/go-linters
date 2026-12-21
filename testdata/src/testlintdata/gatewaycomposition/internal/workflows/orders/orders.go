package orders

type Create struct{}

func (*Create) Execute() error { return nil }

type Ship struct{}

func (Ship) Execute() error { return nil }

type Executor interface {
	Execute() error
}
