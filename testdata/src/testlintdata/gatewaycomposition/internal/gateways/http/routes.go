package http

import (
	"testlintdata/gatewaycomposition/internal/workflows/orders"

	"github.com/gin-gonic/gin"
	"github.com/gosoline-project/authz"
	authzhttp "github.com/gosoline-project/authz/httpserver"
	"github.com/gosoline-project/httpserver"
)

type handler struct {
	start                *orders.Create
	finish               orders.Ship
	action, read, unused gin.HandlerFunc
}

func routes(r *httpserver.Router, h *handler) {
	r.POST("/create", httpserver.Bind(authz.Decorate(nil, nil, h.create))) // want "Create and Ship"
	r.Handle("POST", "/action", h.action)                                  // want "Create and Ship"
	r.GET("/read", h.read)
	r.GET("/either", authzhttp.Exempt(h.dispatch))
	r.GET("/status", func(*gin.Context) {})
	r.GET("/retry", func(*gin.Context) {
		alias := h.start
		for range 3 {
			if h.start.Execute() == nil {
				return
			}
			alias.Execute()
		}
	})
	r.POST("/after-dispatch", func(c *gin.Context) { // want "Create and Ship"
		h.dispatch(c)
		h.finish.Execute()
	})
	r.POST("/inline", httpserver.Bind(func() error { // want "Create and Ship"
		h.start.Execute()
		return h.ship()
	}))
}

func (h *handler) create() error {
	if err := h.start.Execute(); err != nil {
		return err
	}
	return h.ship()
}

func (h *handler) ship() error { return h.finish.Execute() }

func (h *handler) dispatch(c *gin.Context) {
	if c == nil {
		h.ship()
		return
	}
	h.start.Execute()
}

func newHandler(a *orders.Create, b orders.Ship) *handler {
	return &handler{
		action: bind("write", func() error {
			a.Execute()
			return b.Execute()
		}),
		read: bind("read", a.Execute),
		unused: bind("unused", func() error {
			b.Execute()
			return a.Execute()
		}),
	}
}

func bind(policy string, callback func() error) gin.HandlerFunc {
	return func(*gin.Context) { callback() }
}

type validator struct{}

func (validator) Execute() {}

func ginRoutes(r *gin.Engine, group gin.IRoutes, h *handler, dynamic orders.Executor) {
	r.GET("/middleware", h.unregistered, func(*gin.Context) {})
	r.GET("/ship", func(*gin.Context) { // want "Ship and Create"
		h.ship()
		h.start.Execute()
	})
	group.GET("/both", h.unregistered, func(*gin.Context) { // want "Create and Ship"
		start := func() { h.start.Execute() }
		start()
		h.finish.Execute()
	})
	r.GET("/method-value", gin.HandlerFunc(func(*gin.Context) { // want "Create and Ship"
		run := h.start.Execute
		run()
		h.finish.Execute()
	}))
	r.GET("/factory", h.endpoint())                              // want "Create and Ship"
	r.GET("/wrapped", h.before(func(*gin.Context) { h.ship() })) // want "Create and Ship"
	r.GET("/wrapped-retry", h.before(func(*gin.Context) { h.start.Execute() }))
	r.GET("/ignored", ignore(h.unregistered))
	r.GET("/recursive", func(*gin.Context) { h.retry(1) }) // want "Create and Ship"
	r.GET("/panic", func(*gin.Context) {                   // want "Create and Ship"
		h.start.Execute()
		h.abort()
	})
	r.GET("/unreachable", func(*gin.Context) {
		h.abort()
		h.start.Execute()
	})
	r.GET("/deferred-abort", func(*gin.Context) { // want "Create and Ship"
		defer h.abort()
		h.start.Execute()
	})
	r.GET("/conditional-abort", func(c *gin.Context) { // want "Create and Ship"
		h.start.Execute()
		defer func() {
			if c == nil {
				h.abort()
			}
		}()
	})
	r.GET("/conditional-return", func(c *gin.Context) {
		func() {
			if c == nil {
				h.abort()
			}
		}()
		h.start.Execute()
	})
	r.GET("/unwind", func(*gin.Context) { // want "Ship and Create"
		defer h.start.Execute()
		h.abort()
	})
	r.GET("/defer-stack", func(*gin.Context) { // want "Ship and Create"
		defer h.start.Execute()
		defer h.ship()
		defer func() { panic("abort") }()
	})
	r.GET("/deferred-args", func(*gin.Context) { // want "Ship and Create"
		defer notify(h.ship())
		h.start.Execute()
	})
	r.GET("/deferred-branches", func(c *gin.Context) {
		if c == nil {
			defer h.abort()
		} else {
			defer h.start.Execute()
		}
	})
	r.GET("/notify", func(*gin.Context) { // want "Create and Ship"
		h.start.Execute()
		go notify(h.ship())
	})
	r.GET("/async", func(*gin.Context) {
		h.start.Execute()
		go h.ship()
	})
	r.GET("/validate", func(*gin.Context) {
		validator{}.Execute()
		dynamic.Execute()
		h.start.Execute()
		_ = func() { h.finish.Execute() }
	})
	r.GET("/switch", func(c *gin.Context) {
		switch {
		case c == nil:
			h.ship()
		default:
			h.start.Execute()
		}
	})
}

func (h *handler) unregistered(*gin.Context) {
	h.start.Execute()
	h.finish.Execute()
}

type unrelated struct{}

func (unrelated) GET(string, gin.HandlerFunc) {}

func other(r unrelated, h *handler) { r.GET("/not-http", h.unregistered) }

func (h *handler) endpoint() gin.HandlerFunc {
	return func(*gin.Context) {
		h.start.Execute()
		h.ship()
	}
}

func (h *handler) before(next gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		h.start.Execute()
		next(c)
	}
}

func ignore(gin.HandlerFunc) gin.HandlerFunc {
	return func(*gin.Context) {}
}

func (h *handler) abort() {
	h.ship()
	panic("abort")
}

func (h *handler) retry(n int) {
	if n == 0 {
		h.ship()
		return
	}
	h.start.Execute()
	h.retry(n - 1)
}

func notify(error) {}
