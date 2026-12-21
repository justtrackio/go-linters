package orders

import (
	"context"
	"testlintdata/consumercomposition/internal/workflows/orders"
)

type subscriber struct {
	create *orders.Create
	ship   orders.Ship
}

func (s subscriber) Consume(ctx context.Context, event int) error {
	return s.Handle(ctx, event)
}

func (s subscriber) Handle(ctx context.Context, event int) error { // want "Handle sequences workflows Create and Ship"
	if event < 0 {
		return nil
	}
	s.create.Execute(ctx, event)
	return s.ship.Execute(ctx, event)
}

func (s subscriber) Transform(ctx context.Context, event int) (*int, error) { // want "Transform sequences workflows Ship and Create"
	s.ship.Execute(ctx, event)
	return &event, s.create.Execute(ctx, event)
}

func (s subscriber) Persist(ctx context.Context, model int, op string) error { // want "Persist sequences workflows Create and Ship"
	s.create.Execute(ctx, model)
	return s.ship.Execute(ctx, model)
}

type processor struct{ target *subscriber }

func (p processor) Consume(ctx context.Context, event int) error { // want "Consume sequences workflows Create and Ship"
	if err := p.target.Handle(ctx, event); err != nil {
		return err
	}
	p.target.create.Execute(ctx, event)
	return p.target.ship.Execute(ctx, event)
}

func (p processor) Transform(ctx context.Context, event int) error { // want "Transform sequences workflows Ship and Create"
	return p.target.Handle(ctx, p.prepare(ctx, event))
}

func (p processor) prepare(ctx context.Context, event int) int {
	p.target.ship.Execute(ctx, event)
	p.target.create.Execute(ctx, event)
	return event
}

type relay[T any] struct{ target *subscriber }

func (r relay[T]) Handle(ctx context.Context, event int) error { // want "Handle sequences workflows Create and Ship"
	r.target.create.Execute(ctx, event)
	return r.target.ship.Execute(ctx, event)
}

func (r relay[T]) Consume(ctx context.Context, event int) error {
	return r.Handle(ctx, event)
}
