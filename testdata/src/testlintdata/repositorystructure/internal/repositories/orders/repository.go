package orders

import "database/sql"

type Repository interface {
	Reader
	Save(Order) error
}

type Reader interface {
	Load() (Order, error)
}

type Order struct{ ID sql.NullInt64 }

func (Order) Load() (Order, error) { return Order{}, nil }

type misplaced struct{} // want "move Repository implementation misplaced"

func (*store) Save(Order) error { return nil } // want "move Repository method Save"
