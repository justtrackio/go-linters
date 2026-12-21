package orders

import "testlintdata/layeraccess/internal/repositories/orders"

type Store = orders.Repository

type Service struct {
	Store
	Orders orders.Repository
}

func (s *Service) Repository() Store { return s.Orders }
func (s *Service) Update() error     { return s.Orders.Save() }
