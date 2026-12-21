package consumers

import (
	"context"

	"testlintdata/dependencybundle/internal/workflows"
)

type flows struct {
	place *workflows.Place
}

type alias = *flows

type resources struct {
	orders alias
}

type consumer struct {
	deps *resources // want "dependency collection"
}

func (c *consumer) Consume(ctx context.Context, id int) error {
	return c.deps.orders.place.Execute(ctx, id)
}
