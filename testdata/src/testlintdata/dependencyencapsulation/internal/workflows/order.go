package workflows

import (
	"context"
	"io"
	"testlintdata/dependencyencapsulation/internal/model"
	"testlintdata/dependencyencapsulation/internal/services/checkout"
	"testlintdata/dependencyencapsulation/internal/services/checkout/mocks"
)

type orders = *checkout.Service

type finder interface {
	Find(context.Context, int) (model.Order, error)
}

type logger interface{ Log(context.Context, string) error }
type metrics interface{ Flush(context.Context) error }

type Place struct {
	Orders orders          // want "Place.Orders"
	Reader checkout.Reader // want "Place.Reader"
	Lookup finder          // want "Place.Lookup"
	Backup finder          // want "Place.Backup"
	Other  finder
	Logger logger
	Stats  metrics
	Input  io.Reader
	Model  model.Service
	Mock   *mocks.Service
	Config checkout.Config
	orders *checkout.Service
}

func NewPlace(s *checkout.Service) *Place {
	p := &Place{Lookup: s}
	p.Backup = s
	p.Backup = p.Orders
	return p
}

func (p *Place) Execute(context.Context) (
	order model.Order,
	service orders, // want "Place.Execute must not return dependency checkout.Service"
	reader checkout.Reader, // want "Place.Execute must not return dependency checkout.Reader"
	repo checkout.Backend, // want "Place.Execute must not return dependency orders.MySQL"
	client checkout.Catalog, // want "Place.Execute must not return dependency catalog.Client"
	err error,
) {
	return order, p.orders, p.Reader, p.orders.Concrete, p.orders.Client, nil
}

func (p *Place) Service() *checkout.Service { return p.orders }

type Retry struct {
	*Place // want "Retry.Place"
	Request Request
}

type Search struct {
	Orders finder // want "Search.Orders"
}

func NewSearch(s *checkout.Service) Search { return Search{s} }

func (s Search) Execute(_ context.Context, service *checkout.Service) (model.Service, checkout.Config, finder) {
	return model.Service{}, service.Config, s.Orders
}

type Request struct{ ID int }
type helper struct{ Public *checkout.Service }
