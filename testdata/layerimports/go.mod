module example.com/shop

go 1.27.0

require (
	example.com/shop/internal/services/rates v0.0.0
	example.com/shop/internal/services/shipping v0.0.0
)

replace example.com/shop/internal/services/rates => ./internal/services/rates

replace example.com/shop/internal/services/shipping => ./shipping
