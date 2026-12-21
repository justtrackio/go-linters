package gateways

import (
	"context"

	"testlintdata/dependencybundle/internal/workflows"
)

type handler struct {
	flows struct { // want "dependency collection"
		place *workflows.Place
	}
}

func (h *handler) Handle(ctx context.Context, id int) error {
	return h.flows.place.Execute(ctx, id)
}
