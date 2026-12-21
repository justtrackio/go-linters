package orders

import "testlintdata/dependencyresolution/internal/services/orders"

type TestOrder struct{}

func (TestOrder) Execute() {
	orders.New()
	_ = orders.Service{}
}
