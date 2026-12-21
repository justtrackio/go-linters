package catalog

import "context"

type Client interface {
	Check(context.Context, int) error
}

type Options struct {
	Endpoint string
}
