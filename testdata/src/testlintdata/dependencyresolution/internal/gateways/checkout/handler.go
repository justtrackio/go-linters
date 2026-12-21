package checkout

import (
	"testlintdata/dependencyresolution/internal/workflows/orders"

	"github.com/gin-gonic/gin"
)

func Handle(*gin.Context) { // want Handle:"orders.NewSubmit"
	orders.NewSubmit()
}
