package checkout

import (
	_ "testlintdata/layerimports/internal/model/api"
	_ "testlintdata/layerimports/internal/services/clock" // want "clients must not import services"
)
