package orders

import (
	"context"
	"testlintdata/layeraccess/internal/services/orders"
)

type Update struct{ Service *orders.Service }

func (w *Update) Execute(ctx context.Context) error {
	w.Service.Orders.Save() // want "workflows must not access repositories method Save"
	repo := w.Service.Repository()
	defer repo.Close() // want "workflows must not access repositories method Close"
	repo.Save()        // want "workflows must not access repositories method Save"
	_ = w.Service.Save // want "workflows must not access repositories method Save"
	return w.Service.Update()
}
