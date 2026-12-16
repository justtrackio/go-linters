package checkout

import (
	_ "testlintdata/layerimports/internal/clients/checkout" // want "subscribers must not import clients"
	_ "testlintdata/layerimports/internal/model/api"
	_ "testlintdata/layerimports/internal/workflows/notify"
)
