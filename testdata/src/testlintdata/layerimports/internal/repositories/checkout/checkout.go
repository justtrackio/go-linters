package checkout

import (
	_ "testlintdata/layerimports/internal/clients/checkout" // want "repositories must not import clients"
	_ "testlintdata/layerimports/internal/model/api"
)

type Repository interface {
	Save() error
}
