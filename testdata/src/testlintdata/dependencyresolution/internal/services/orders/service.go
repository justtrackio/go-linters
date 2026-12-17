package orders

import (
	"context"
	"testlintdata/dependencyresolution/internal/clients/catalog"
)

type Service struct{}

func New() (*Service, error) { return &Service{}, nil }

type result = Service

func NewFromConfig() result { return Service{} }

func ForRequest() Service { return NewFromConfig() }

func (*Service) Load(ctx context.Context) {
	catalog.Lookup(ctx)
}

func NewID() int { return 1 }

func ProvideID() int { return 2 }
