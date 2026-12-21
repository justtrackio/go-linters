package checkout

import (
	_ "testlintdata/layerimports/internal/legacy/services"
	_ "testlintdata/layerimports/internal/model/api"
	_ "testlintdata/layerimports/internal/producers"
	_ "testlintdata/layerimports/internal/services/clock" // want "model must not import services"
)
