package checkout

import (
	"context"
	"testlintdata/dependencyencapsulation/internal/clients/catalog"
	"testlintdata/dependencyencapsulation/internal/model"
	"testlintdata/dependencyencapsulation/internal/repositories/orders"
)

type store = orders.Repository

type Service struct {
	Store          store         // want "Service.Store"
	Concrete       *orders.MySQL // want "Service.Concrete"
	catalog.Client               // want "Service.Client"
	private        orders.Repository
	Result         catalog.Response
	Config         Config
}

func (*Service) Find(_ context.Context, id int) (model.Order, error) {
	return model.Order{ID: id}, nil
}

type Config struct{ Store orders.Repository }

type Reader interface {
	Find(context.Context, int) (model.Order, error)
}
