package catalog

import (
	"context"

	"github.com/justtrackio/gosoline/pkg/appctx"
)

func Lookup(ctx context.Context) { // want Lookup:"appctx.Provide"
	appctx.Provide(ctx, "catalog", func() (int, error) { return 1, nil })
}
