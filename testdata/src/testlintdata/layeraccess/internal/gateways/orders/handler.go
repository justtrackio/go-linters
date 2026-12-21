package orders

import (
	"context"
	"testlintdata/layeraccess/internal/workflows/orders"
)

func handle(ctx context.Context, w *orders.Update) error {
	w.Service.Update() // want "gateways must not access services method Update"
	return w.Execute(ctx)
}
