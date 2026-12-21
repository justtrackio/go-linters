package orders

import (
	"context"
	"testlintdata/dependencyresolution/internal/clients/catalog"
	"testlintdata/dependencyresolution/internal/repositories/stock"
)

type Service struct{ stock stock.Repository } // want Service:"service"

func New() (*Service, error) { // want New:"orders.New"
	stock.New()
	catalog.New()
	return &Service{}, nil
}

type result = Service

func NewFromConfig() result { return Service{} } // want NewFromConfig:"orders.NewFromConfig"

func ForRequest() Service { return NewFromConfig() } // want ForRequest:"orders.NewFromConfig"

func (*Service) Load(ctx context.Context) {
	catalog.Lookup(ctx) // want "Load resolves a dependency through Lookup .*appctx.Provide"
	catalog.New()       // want "Load resolves a dependency through New .*catalog.New"
	stock.NewExtended() // want "Load resolves a dependency through NewExtended .*stock.NewExtended"
	catalog.NewOptions()
}

func NewID() int { return 1 }

func ProvideID() int { return 2 }

func (s Service) Save(ctx context.Context) {
	s.lookup()         // want "Save resolves a dependency through lookup .*stock.New"
	stock.Provide(ctx) // want "Save resolves a dependency through Provide .*stock.Provide"
	New()              // want "Save resolves a dependency through New .*orders.New"
	stock.NewID()
	s.Load(ctx)
}

func (Service) lookup() { stock.New() }

type Options struct{}

func (Options) Setup() { stock.New() } // want Setup:"stock.New"
