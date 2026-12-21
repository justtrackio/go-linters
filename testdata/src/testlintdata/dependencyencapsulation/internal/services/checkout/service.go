package checkout

import (
	"context"
	"testlintdata/dependencyencapsulation/internal/clients/catalog"
	"testlintdata/dependencyencapsulation/internal/model"
	"testlintdata/dependencyencapsulation/internal/repositories/orders"
)

type (
	store   = orders.Repository
	Backend = *orders.MySQL
	Catalog = catalog.Client
)

type Service struct {
	backend                      // want "Service.Storage must not return dependency orders.Repository"
	Store          store         // want "Service.Store"
	Concrete       *orders.MySQL // want "Service.Concrete"
	catalog.Client               // want "Service.Client"
	private        orders.Repository
	Result         catalog.Response
	Config         Config
}

type backend struct{ store orders.Repository }

func (b *backend) Storage() orders.Repository { return b.store }

func (*Service) Find(_ context.Context, id int) (model.Order, error) {
	return model.Order{ID: id}, nil
}

func NewService(repo orders.Repository) (*Service, orders.Repository) {
	return &Service{private: repo}, repo
}

func (s *Service) Repository() store { // want "Service.Repository must not return dependency orders.Repository"
	return s.private
}

func (s Service) Dependencies() (
	model.Order,
	*orders.MySQL, // want "Service.Dependencies must not return dependency orders.MySQL"
	catalog.Client, // want "Service.Dependencies must not return dependency catalog.Client"
	error,
) {
	return model.Order{}, s.Concrete, s.Client, nil
}

func (s Service) repository() store { return s.private }

func (s *Service) With(repo orders.Repository, client catalog.Client) (*Service, Reader) {
	return &Service{private: repo, Client: client}, s
}

func (s Service) Snapshot() (catalog.Response, Config) { return s.Result, s.Config }

type Config struct{ Store orders.Repository }

func (c Config) Repository() orders.Repository { return c.Store }

type Reader interface {
	Find(context.Context, int) (model.Order, error)
}
