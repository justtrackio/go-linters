package mocks

import "testlintdata/dependencyencapsulation/internal/repositories/orders"

type Service struct{ Store orders.Repository }
