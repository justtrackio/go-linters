package services

import (
	. "net/http"

	g "github.com/gin-gonic/gin" // want "must not import github.com/gin-gonic/gin"
)

var _ *g.Context
var _ Handler            // want "http.Handler"
var _ = HandlerFunc(nil) // want "http.HandlerFunc"
