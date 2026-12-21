package wiring

import "testlintdata/dependencybundle/internal/repositories/orders"

type Resources struct {
	Stores *orders.Stores
}
