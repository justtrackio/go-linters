package gateways_test

import (
	_ "testlintdata/layertestisolation/internal/clients/mocks"      // want "gateways.*clients"
	_ "testlintdata/layertestisolation/internal/repositories/mocks" // want "gateways.*repositories"
	mocks "testlintdata/layertestisolation/internal/services/billing"
	billing "testlintdata/layertestisolation/internal/services/billing/mocks" // want "gateways.*services"
	_ "testlintdata/layertestisolation/internal/services/other/mocks"
	_ "testlintdata/layertestisolation/internal/workflows/mocks"
)

var _ = mocks.Mock
var _ = billing.Value
