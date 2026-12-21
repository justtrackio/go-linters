package gateways

import (
	std "context"
	"net/http"

	web "github.com/gin-gonic/gin"
)

type request = *web.Context
type ctx = std.Context

type workflow interface {
	Execute(ctx)
}

func handler(run workflow, next web.HandlerFunc) web.HandlerFunc {
	return func(c request) {
		next(c)
		run.Execute(c.Request.Context())
		run.Execute(c) // want "gin.Context as context.Context"
		var forwarded ctx = c
		run.Execute(forwarded) // want "gin.Context as context.Context"
		forwarded = c.Request.Context()
		run.Execute(forwarded)
		run.Execute(ctx(c))           // want "gin.Context as context.Context"
		run.Execute(std.Background()) // want "context.Background"
	}
}

func serve(r *http.Request, call func(string, ctx)) {
	call("ok", r.Context())
	call("bad", std.TODO()) // want "context.TODO"
}
