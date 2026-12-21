package billing

import (
	_ "testlintdata/layertestisolation/internal/clients/mocks"
	_ "testlintdata/layertestisolation/internal/gateways/mocks" // want "services.*gateways"
	_ "testlintdata/layertestisolation/internal/repositories/mocks"
	_ "testlintdata/layertestisolation/internal/workflows/mocks" // want "services.*workflows"
)
