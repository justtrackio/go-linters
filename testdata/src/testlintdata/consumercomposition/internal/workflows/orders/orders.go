package orders

import "context"

type Create struct{}

func (*Create) Execute(context.Context, int) error { return nil }

type Ship struct{}

func (Ship) Execute(context.Context, int) error { return nil }

type Executor interface {
	Execute(context.Context, int) error
}
