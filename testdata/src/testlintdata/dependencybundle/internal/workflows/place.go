package workflows

import (
	"context"
	"testlintdata/dependencybundle/internal/services/checkout"
)

type services struct {
	checkout *checkout.Service
}

type Place struct {
	checkout *checkout.Service
	infra    checkout.Infrastructure
}

func NewPlace(deps services, infra checkout.Infrastructure) *Place { // want "dependency collection"
	return &Place{checkout: deps.checkout, infra: infra}
}

func (p *Place) Execute(ctx context.Context, id int) error {
	return p.checkout.Save(ctx, id)
}
