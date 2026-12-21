//go:build integration || go1.21

package orders

import (
	_ "testlintdata/layertestisolation/internal/clients/mocks"      // want "workflows.*clients"
	_ "testlintdata/layertestisolation/internal/repositories/mocks" // want "workflows.*repositories"
	_ "testlintdata/layertestisolation/internal/services/billing/mocks"
)
