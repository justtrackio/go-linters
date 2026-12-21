package stock

import "context"

type Repository interface {
	Count() int
}

func New() Repository { return nil } // want New:"stock.New"

func Provide(context.Context) (Repository, error) { return nil, nil } // want Provide:"stock.Provide"

func NewID() int { return 1 }

type Extended interface {
	Repository
	Close() error
}

func NewExtended() Extended { return nil } // want NewExtended:"stock.NewExtended"
