package gateways

import (
	_ "example.com/shop/internal/services/orders" // want "gateways must not import services"
	_ "example.com/shop/internal/services/rates/tax"
	_ "example.com/shop/internal/services/shipping"
	_ "example.com/shop/internal/services/shipping/local" // want "gateways must not import services"
)
