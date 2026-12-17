package checkout

import (
	_ "testlintdata/layerimports/internal/clients/checkout"
	_ "testlintdata/layerimports/internal/model/api"
	_ "testlintdata/layerimports/internal/repositories/checkout"
	_ "testlintdata/layerimports/internal/services/clock"
	_ "testlintdata/layerimports/internal/workflows/notify" // want "services must not import workflows"
)
