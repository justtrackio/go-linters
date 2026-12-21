package checkout

import (
	_ "testlintdata/layerimports/internal/model/api"
	_ "testlintdata/layerimports/internal/repositories/checkout" // want "consumers must not import repositories"
	_ "testlintdata/layerimports/internal/workflows/notify"
)
