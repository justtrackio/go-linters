package orders

import (
	"context"
	"testlintdata/dependencyresolution/internal/workflows/orders"

	"github.com/justtrackio/gosoline/pkg/appctx"
)

type subscriber struct{}

func (subscriber) Handle(ctx context.Context, event int) error {
	orders.NewSubmit() // want "Handle resolves a dependency through NewSubmit .*subscriber constructor"
	return nil
}

func (subscriber) Transform(ctx context.Context, event int) (*int, error) {
	appctx.Get[int](ctx, "key") // want "Transform resolves a dependency through Get .*appctx.Get"
	return &event, nil
}

func (subscriber) Persist(ctx context.Context, model any, op string) error {
	orders.NewFetch() // want "Persist resolves a dependency through NewFetch .*subscriber constructor"
	return nil
}
