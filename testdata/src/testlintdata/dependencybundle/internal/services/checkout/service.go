package checkout

import (
	"context"
	"testlintdata/dependencybundle/internal/clients/catalog"
	"testlintdata/dependencybundle/internal/repositories/orders"
	"testlintdata/dependencybundle/internal/wiring"

	"github.com/justtrackio/gosoline/pkg/appctx"
	"github.com/justtrackio/gosoline/pkg/log"
)

type clock interface{ Now() int64 }

type Infrastructure struct {
	logger log.Logger
	clock  clock
}

type Service struct {
	orders orders.Repository
	infra  Infrastructure
	remote struct{ Catalog catalog.Client } // want "dependency collection"
	config catalog.Options
}

func NewService(repo orders.Repository, infra Infrastructure, config catalog.Options) *Service {
	return &Service{orders: repo, infra: infra, config: config}
}

func NewFromResources(resources *wiring.Resources) *Service { // want "dependency collection containing Stores.Orders"
	return &Service{orders: resources.Stores.Orders}
}

func ProvideService(ctx context.Context) (*Service, error) {
	return appctx.Provide(ctx, "checkout", func() (*Service, error) {
		stores, err := appctx.Get[*orders.Stores](ctx, "stores") // want "dependency collection"
		if err != nil {
			return nil, err
		}

		return &Service{orders: stores.Orders}, nil
	})
}

func (s *Service) Save(ctx context.Context, id int) error {
	return s.orders.Save(ctx, id)
}

func (s *Service) SaveInTransaction(ctx context.Context, tx *orders.Transaction, id int) error {
	return tx.Run(func(stores orders.Stores) error {
		return stores.Orders.Save(ctx, id)
	})
}

func createOrder(stores orders.Stores) error {
	return stores.Orders.Save(context.Background(), 1)
}

func (s *Service) CreateInTransaction(tx *orders.Transaction) error {
	return tx.Run(createOrder)
}
