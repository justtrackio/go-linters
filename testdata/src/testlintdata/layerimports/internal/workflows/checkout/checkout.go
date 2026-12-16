package checkout

import (
	_ "testlintdata/layerimports/internal/gateways/checkout" // want "workflows must not import gateways"
	_ "testlintdata/layerimports/internal/model/api"
	storage "testlintdata/layerimports/internal/repositories/checkout" // want "workflows must not import repositories"
	_ "testlintdata/layerimports/internal/services/checkout"
	_ "testlintdata/layerimports/internal/workflows/notify" // want "workflows must not import workflows"
)

func Save(repository storage.Repository) error {
	return repository.Save()
}
