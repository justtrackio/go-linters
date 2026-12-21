package stock

import "context"

type Repository interface {
	Count() int
}

func New() Repository { return nil } // want New:"stock.New"

func Provide(context.Context) (Repository, error) { return nil, nil } // want Provide:"stock.Provide"

func NewID() int { return 1 }
