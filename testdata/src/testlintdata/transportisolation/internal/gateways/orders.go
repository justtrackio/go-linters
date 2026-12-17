package gateways

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gosoline-project/httpserver"
)

func Register(router *httpserver.Router, handler gin.HandlerFunc) {
	router.GET(http.MethodGet, handler)
}

var _ http.HandlerFunc
