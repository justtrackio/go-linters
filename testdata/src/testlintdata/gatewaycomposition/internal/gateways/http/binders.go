package http

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/gosoline-project/authz"
	"github.com/gosoline-project/httpserver"
)

func bindOperation[I, O any](next func(*I) (O, error)) gin.HandlerFunc {
	return bindPolicy(func(_ context.Context, input *I) (O, error) {
		return next(input)
	})
}

func bindPolicy[I, O any](next func(context.Context, *I) (O, error)) gin.HandlerFunc {
	decorated := authz.Decorate(nil, nil, func(ctx context.Context, input *I) (O, error) {
		return next(ctx, input)
	}, nil)

	return bindRaw(func(ctx context.Context, _ *http.Request, input *I) (O, error) {
		return decorated(ctx, input)
	})
}

func bindRaw[I, O any](next func(context.Context, *http.Request, *I) (O, error), binders ...any) gin.HandlerFunc {
	return httpserver.BindR(func(_ context.Context, req *http.Request, input *I) (O, error) {
		return next(req.Context(), req, input)
	}, binders...)
}

func typedRoutes(r *httpserver.Router, h *handler) {
	r.POST("/submit", bindOperation(func(*int) (int, error) { // want "Create and Ship"
		return 0, h.create()
	}))
	r.POST("/single", bindOperation(func(*int) (int, error) {
		return 0, h.ship()
	}))
	r.GET("/raw", httpserver.BindNR[int](func(context.Context, *http.Request) (int, error) { // want "Create and Ship"
		return 0, h.create()
	}))
	r.GET("/plain", httpserver.BindN(func(context.Context) (int, error) { // want "Create and Ship"
		return 0, h.create()
	}))
	r.GET("/events-empty-raw", httpserver.BindSseNR(func(context.Context, *http.Request, *httpserver.SseWriter) error { // want "Create and Ship"
		return h.create()
	}))
	r.GET("/unrelated", BindR(h.unregistered))
	r.GET("/tuple", httpserver.Bind(authz.Decorate(parts(h))))
}

func BindR(gin.HandlerFunc) gin.HandlerFunc { return func(*gin.Context) {} }

func parts(h *handler) (any, any, func() error) { return nil, nil, h.ship }
