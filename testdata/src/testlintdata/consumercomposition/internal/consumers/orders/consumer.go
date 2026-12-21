package orders

import (
	"context"
	"testlintdata/consumercomposition/internal/workflows/orders"
)

type consumer struct {
	create  *orders.Create
	ship    orders.Ship
	dynamic orders.Executor
}

func (c *consumer) Consume(ctx context.Context, event int, attrs map[string]string) (bool, error) { // want "Consume sequences workflows Create and Ship; move the sequence into one workflow"
	if err := c.create.Execute(ctx, event); err != nil {
		return false, err
	}
	return true, c.finish(ctx, event)
}

func (c *consumer) finish(ctx context.Context, event int) error {
	ship := c.ship.Execute
	return ship(ctx, event)
}

func (c *consumer) Handle(ctx context.Context, event int) error {
	if event < 0 {
		return nil
	}
	if event == 0 {
		return c.finish(ctx, event)
	}
	if err := c.create.Execute(ctx, event); err != nil {
		return c.create.Execute(ctx, event)
	}
	return c.dynamic.Execute(ctx, event)
}

func (c *consumer) Init(ctx context.Context, config int) error {
	c.create.Execute(ctx, config)
	return c.finish(ctx, config)
}

func (c *consumer) Transform(ctx context.Context, event int) error {
	return c.Init(ctx, event)
}

func Handle(ctx context.Context, c *consumer) error { return c.Init(ctx, 1) }

type unrelated struct{ c *consumer }

func (u unrelated) Consume(ctx context.Context) error { return u.c.Init(ctx, 1) }
func (u unrelated) Handle(ctx any, event int) error   { return u.c.Init(context.Background(), event) }
