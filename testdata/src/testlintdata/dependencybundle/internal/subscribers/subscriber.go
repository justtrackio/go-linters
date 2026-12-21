package subscribers

import (
	"context"

	"testlintdata/dependencybundle/internal/model"
	"testlintdata/dependencybundle/internal/workflows"
)

type subscriber struct {
	place *workflows.Place
	match model.Order
}

func ProvideSubscriber(deps struct{ Place *workflows.Place }, match model.Order) *subscriber { // want "dependency collection"
	return &subscriber{place: deps.Place, match: match}
}

func (s *subscriber) Persist(ctx context.Context, order model.Order) error {
	if order != s.match {
		return nil
	}

	return s.place.Execute(ctx, order.ID)
}
