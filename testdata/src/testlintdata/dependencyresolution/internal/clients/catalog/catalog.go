package catalog

import (
	"context"

	"github.com/justtrackio/gosoline/pkg/appctx"
)

func Lookup(ctx context.Context) {
	appctx.Provide(ctx, "catalog", func() (int, error) { return 1, nil })
}
