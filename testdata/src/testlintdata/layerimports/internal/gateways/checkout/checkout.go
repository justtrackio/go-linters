package checkout

import (
	_ "testlintdata/layerimports/internal/consumers/checkout" // want "gateways must not import consumers"
	_ "testlintdata/layerimports/internal/gateways/health"
	_ "testlintdata/layerimports/internal/model/api"
	_ "testlintdata/layerimports/internal/services/checkout" // want "gateways must not import services"
	_ "testlintdata/layerimports/internal/workflows/notify"
)
