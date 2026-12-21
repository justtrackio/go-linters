package gateways

import (
	"github.com/gin-gonic/gin"
	"testlintdata/gatewaycomposition/internal/workflows/orders"
)

func routes(r *gin.Engine, a *orders.Create, b orders.Ship) {
	r.GET("/both", func(*gin.Context) {
		a.Execute()
		b.Execute()
	})
}
