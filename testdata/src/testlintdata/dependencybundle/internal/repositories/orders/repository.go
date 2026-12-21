package orders

import "context"

type Repository interface {
	Save(context.Context, int) error
}

type Stores struct {
	Orders Repository
}

type Transaction struct {
	stores Stores
}

func (tx *Transaction) Run(fn func(Stores) error) error {
	return fn(tx.stores)
}
