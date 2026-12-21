package workflows

import "context"

type Request struct{ ID int }
type Place struct{}

func (workflow *Place) Execute(context.Context, Request) error { return nil }
