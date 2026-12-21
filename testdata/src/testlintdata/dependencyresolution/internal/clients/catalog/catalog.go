package catalog

import (
	"context"

	"github.com/justtrackio/gosoline/pkg/appctx"
)

func Lookup(ctx context.Context) { // want Lookup:"appctx.Provide"
	appctx.Provide(ctx, "catalog", func() (int, error) { return 1, nil })
}

type (
	Client  struct{}
	Options struct{}
)

func New() *Client { return &Client{} } // want New:"catalog.New"

func NewOptions() Options { return Options{} }
