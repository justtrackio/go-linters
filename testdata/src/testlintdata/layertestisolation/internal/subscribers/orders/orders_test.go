package orders

import (
	_ "testlintdata/layertestisolation/internal/clients/mocks"          // want "subscribers unit tests must not import clients mocks"
	_ "testlintdata/layertestisolation/internal/repositories/mocks"     // want "subscribers unit tests must not import repositories mocks"
	_ "testlintdata/layertestisolation/internal/services/billing/mocks" // want "subscribers unit tests must not import services mocks"
	_ "testlintdata/layertestisolation/internal/workflows/mocks"
)
