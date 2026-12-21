package http

import (
	"context"
	"net/http"
	"testlintdata/dependencyresolution/internal/gateways/checkout"
	"testlintdata/dependencyresolution/internal/workflows/orders"

	"github.com/gin-gonic/gin"
	"github.com/gosoline-project/authz"
	"github.com/gosoline-project/httpserver"
	"github.com/justtrackio/gosoline/pkg/appctx"
)

type handler struct {
	create, read, unused gin.HandlerFunc
}

func factory() func() *handler {
	return func() *handler {
		submit := orders.NewSubmit()
		_ = &orders.Submit{} // want "do not construct workflow orders.Submit directly"
		return &handler{
			create: bind(func(ctx context.Context, _ *int) error {
				orders.NewFetch() // want "HTTP handler resolves a dependency through NewFetch .*orders.NewFetch"
				return nil
			}),
			read: bind(func(ctx context.Context, _ *int) error {
				submit.Execute(ctx)
				return nil
			}),
			unused: bind(func(context.Context, *int) error {
				orders.NewFetch()
				return nil
			}),
		}
	}
}

func bind[I any](next func(context.Context, *I) error) gin.HandlerFunc {
	decorated := authz.Decorate(nil, nil, next, nil)
	return httpserver.BindR(func(_ context.Context, req *http.Request, input *I) (int, error) {
		return 0, decorated(req.Context(), input)
	})
}

func routes(r *httpserver.Router, g *gin.Engine, h *handler) {
	r.POST("/create", h.create)
	r.POST("/alias", h.create)
	r.GET("/read", h.read)
	r.GET("/named", h.named)
	r.GET("/checkout", checkout.Handle) // want "HTTP handler resolves a dependency through Handle .*orders.NewSubmit"
	r.GET("/wrapped", httpserver.BindNR(func(ctx context.Context, _ *http.Request) (int, error) {
		return appctx.Get[int](ctx, "key") // want "HTTP handler resolves a dependency through Get .*appctx.Get"
	}))
	g.GET("/inline", h.middleware, func(*gin.Context) {
		orders.NewSubmit()    // want "HTTP handler resolves a dependency through NewSubmit .*orders.NewSubmit"
		orders.BuildSubmit()  // want "HTTP handler resolves a dependency through BuildSubmit .*orders.BuildSubmit"
		orders.CreateSubmit() // want "HTTP handler resolves a dependency through CreateSubmit .*orders.CreateSubmit"
		orders.NewID()
		_ = func() { orders.NewSubmit() }
	})
	g.GET("/factory", endpoint())
}

func endpoint() gin.HandlerFunc {
	orders.NewFetch()
	return func(*gin.Context) {
		orders.NewSubmit() // want "HTTP handler resolves a dependency through NewSubmit"
	}
}

func (*handler) named(*gin.Context) {
	lookup() // want "HTTP handler resolves a dependency through lookup .*orders.NewFetch"
}

func lookup() { orders.NewFetch() }

func (*handler) middleware(*gin.Context) { lookup() }
