package orders

import "database/sql"

type store struct{ db *sql.DB }

func (*store) Load() (Order, error) { return Order{}, nil }

func (misplaced) Save(Order) error     { return nil }
func (misplaced) Load() (Order, error) { return Order{}, nil }

type Cache struct{ store }
