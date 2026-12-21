package consumers_test

import (
	_ "testlintdata/layertestisolation/internal/clients/mocks"          // want "consumers unit tests must not import clients mocks"
	_ "testlintdata/layertestisolation/internal/repositories/mocks"     // want "consumers unit tests must not import repositories mocks"
	_ "testlintdata/layertestisolation/internal/services/billing/mocks" // want "consumers unit tests must not import services mocks"
	_ "testlintdata/layertestisolation/internal/services/other/mocks"
	_ "testlintdata/layertestisolation/internal/workflows/mocks"
)
