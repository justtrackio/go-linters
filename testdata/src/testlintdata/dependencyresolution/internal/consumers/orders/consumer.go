package orders

import (
	"context"
	"testlintdata/dependencyresolution/internal/workflows/orders"
)

type callback struct{ submit orders.Submit }

func newCallback() *callback {
	return &callback{submit: orders.NewSubmit()}
}

func (c *callback) Consume(ctx context.Context, event int, attributes map[string]string) (bool, error) {
	c.submit.Execute(ctx)
	c.load() // want "Consume resolves a dependency through load .*orders.NewFetch.*consumer constructor"
	return true, nil
}

func (*callback) load() { orders.NewFetch() }

func (callback) Init(context.Context) error { // want Init:"orders.NewSubmit"
	orders.NewSubmit()
	return nil
}
