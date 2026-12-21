package workflowslegacy

import "testlintdata/dependencyresolution/internal/services/orders"

type Legacy struct{}

func (Legacy) Execute() { orders.New() }
