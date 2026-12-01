package httpserver

import "github.com/gin-gonic/gin"

func Exempt[H any](handler H) H { return handler }

type Pretender struct{}

func (Pretender) Exempt(handler gin.HandlerFunc) gin.HandlerFunc { return handler }
